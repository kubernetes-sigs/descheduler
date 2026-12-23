/*
Copyright 2026 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package removepodsviolatingtopologyspreadconstraint

import (
	"os"

	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

// readDefaultConstraints returns the PodTopologySpread defaultConstraints of the
// default-scheduler profile of a KubeSchedulerConfiguration file.
func readDefaultConstraints(path string) ([]v1.TopologySpreadConstraint, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var config struct {
		Profiles []struct {
			SchedulerName string `json:"schedulerName"`
			PluginConfig  []struct {
				Name string `json:"name"`
				Args struct {
					DefaultConstraints []v1.TopologySpreadConstraint `json:"defaultConstraints"`
				} `json:"args"`
			} `json:"pluginConfig"`
		} `json:"profiles"`
	}
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	for _, profile := range config.Profiles {
		if profile.SchedulerName != "" && profile.SchedulerName != v1.DefaultSchedulerName {
			continue
		}
		for _, plugin := range profile.PluginConfig {
			if plugin.Name == "PodTopologySpread" {
				return plugin.Args.DefaultConstraints, nil
			}
		}
	}
	return nil, nil
}

// podConstraints returns the pod's own constraints. When the pod has none, it returns the
// scheduler default constraints, scoped to the pods of the same controller, like kube-scheduler.
func (d *RemovePodsViolatingTopologySpreadConstraint) podConstraints(pod *v1.Pod) []v1.TopologySpreadConstraint {
	if len(pod.Spec.TopologySpreadConstraints) > 0 || len(d.defaultConstraints) == 0 {
		return pod.Spec.TopologySpreadConstraints
	}
	selector := defaultSelector(pod)
	if selector == nil {
		return nil
	}
	constraints := make([]v1.TopologySpreadConstraint, 0, len(d.defaultConstraints))
	for _, constraint := range d.defaultConstraints {
		constraint.LabelSelector = selector
		constraints = append(constraints, constraint)
	}
	return constraints
}

// defaultSelector approximates the kube-scheduler default selector (the selector of the
// pod's ReplicaSet, StatefulSet or ReplicationController) with the pod's own labels,
// minus the labels that differ between pods of the same controller.
// It returns nil for other pods, which kube-scheduler does not spread by default.
func defaultSelector(pod *v1.Pod) *metav1.LabelSelector {
	for _, owner := range pod.OwnerReferences {
		switch owner.Kind {
		case "ReplicaSet", "StatefulSet", "ReplicationController":
			matchLabels := make(map[string]string, len(pod.Labels))
			for key, value := range pod.Labels {
				switch key {
				case appsv1.StatefulSetPodNameLabel, appsv1.PodIndexLabel, appsv1.ControllerRevisionHashLabelKey:
					continue
				}
				matchLabels[key] = value
			}
			return &metav1.LabelSelector{MatchLabels: matchLabels}
		}
	}
	return nil
}
