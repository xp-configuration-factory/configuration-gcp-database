// Package main generates the E2ETest for SQLInstance: two networks, two password Secrets and a MySQL and a
// PostgreSQL SQLInstance, applied and waited for until Ready, then deleted. The ProviderConfig authenticates
// through Upbound web identity federation, so the test runs on an Upbound Space and holds no credential.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

const (
	namespace = "default"
	region    = "us-west2"
	// base64 of the throwaway password the test databases are created with
	password = "dXBiMHVuZHIwY2s1ITMxMzM3"
)

func main() {
	manifests := resourcesToItems[metav1alpha1.E2ETestSpecManifestsItem](
		network("e2e-mysql-network"),
		network("e2e-postgres-network"),
		passwordSecret("mysqlsecret"),
		passwordSecret("postgresqlsecret"),
		sqlInstance("test-mysql-xr", platformgcpv1alpha1.SQLInstanceSpecParametersEnginemysql, "8_0", "e2e-mysql-network", "mysqlsecret"),
		sqlInstance("test-postgres-xr", platformgcpv1alpha1.SQLInstanceSpecParametersEnginepostgres, "13", "e2e-postgres-network", "postgresqlsecret"),
	)
	extra := resourcesToItems[metav1alpha1.E2ETestSpecExtraResourcesItem](
		map[string]any{
			"apiVersion": "gcp.m.upbound.io/v1beta1",
			"kind":       "ProviderConfig",
			"metadata":   map[string]any{"name": "default", "namespace": namespace},
			"spec": map[string]any{
				"projectID": "crossplane-playground",
				"credentials": map[string]any{
					"source": "Upbound",
					"upbound": map[string]any{
						"federation": map[string]any{
							"providerID":     "projects/283222062215/locations/global/workloadIdentityPools/solutions-upbound-oidc-pool/providers/solutions-u5d-oidc-pool",
							"serviceAccount": "solutions-u5d-service-account@crossplane-playground.iam.gserviceaccount.com",
						},
					},
				},
			},
		},
	)
	test := metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("e2e-sqlinstance-engines")},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				Version:     ptr.To("2.0.2-up.5"),
				State:       ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelRapid)},
			},
			DefaultConditions:     &[]string{"Ready"}, // condition types, never expressions
			Manifests:             &manifests,
			ExtraResources:        &extra,
			SetupTimeoutSeconds:   ptr.To(600),
			CleanupTimeoutSeconds: ptr.To(600),
			SkipDelete:            ptr.To(false),
			TimeoutSeconds:        ptr.To(4500),
		},
	}
	out, err := yaml.Marshal(map[string]any{"items": []any{test}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func network(name string) map[string]any {
	return map[string]any{
		"apiVersion": "gcp.platform.upbound.io/v1alpha1",
		"kind":       "Network",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"spec": map[string]any{"parameters": map[string]any{
			"id":                 name,
			"region":             region,
			"managementPolicies": []any{"*"},
			"providerConfigName": "default",
		}},
	}
}

func passwordSecret(name string) map[string]any {
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"type":       "Opaque",
		"data":       map[string]any{"password": password},
	}
}

func sqlInstance(name string, engine platformgcpv1alpha1.SQLInstanceSpecParametersEngine, version, networkID, secret string) platformgcpv1alpha1.SQLInstance {
	return platformgcpv1alpha1.SQLInstance{
		APIVersion: ptr.To(platformgcpv1alpha1.SQLInstanceAPIVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformgcpv1alpha1.SQLInstanceKindSQLInstance),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name), Namespace: ptr.To(namespace)},
		Spec: &platformgcpv1alpha1.SQLInstanceSpec{
			Parameters: &platformgcpv1alpha1.SQLInstanceSpecParameters{
				Region:             ptr.To(region),
				Engine:             ptr.To(engine),
				EngineVersion:      ptr.To(version),
				StorageGB:          ptr.To(10),
				NetworkRef:         &platformgcpv1alpha1.SQLInstanceSpecParametersNetworkRef{ID: ptr.To(networkID)},
				PasswordSecretRef:  &platformgcpv1alpha1.SQLInstanceSpecParametersPasswordSecretRef{Name: ptr.To(secret), Key: ptr.To("password")},
				ManagementPolicies: &[]platformgcpv1alpha1.SQLInstanceSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To("default"),
			},
		},
	}
}

func resourcesToItems[T any](resources ...any) []T {
	items := make([]T, 0, len(resources))
	for _, r := range resources {
		var item T
		bs, err := json.Marshal(r)
		if err == nil {
			err = json.Unmarshal(bs, &item)
		}
		if err != nil {
			panic(fmt.Sprintf("converting item: %v", err))
		}
		items = append(items, item)
	}
	return items
}
