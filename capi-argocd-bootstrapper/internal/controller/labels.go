package controller

import (
	"maps"
	"strings"
)

const labelAppInstance = "app.kubernetes.io/instance"

// Cluster label prefixes that are never copied to the ArgoCD secret.
var excludedLabelPrefixes = []string{
	"argocd.argoproj.io/",
	"capi-argocd-bootstrapper/",
}

// argoCDSecretLabels returns the labels for the ArgoCD cluster secret: the
// Cluster's labels, minus keys that would interfere with ArgoCD or this
// controller, plus the fixed labels, which always take precedence.
func argoCDSecretLabels(clusterLabels map[string]string) map[string]string {
	out := make(map[string]string, len(clusterLabels)+2)
	for k, v := range clusterLabels {
		if isExcludedLabel(k) {
			continue
		}
		out[k] = v
	}
	maps.Copy(out, map[string]string{
		labelArgoCDSecretType: "cluster",
		labelManagedBy:        "true",
	})
	return out
}

func isExcludedLabel(key string) bool {
	if key == labelAppInstance {
		return true
	}
	for _, p := range excludedLabelPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}
