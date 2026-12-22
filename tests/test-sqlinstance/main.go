// Package main generates the composition tests for SQLInstance.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	computev1beta1 "dev.upbound.io/models/io/upbound/m/gcp/compute/v1beta1"
	servicenetworkingv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/servicenetworking/v1beta1"
	sqlv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/sql/v1beta1"
	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

const (
	compositionPath = "apis/sqlinstances/composition.yaml"
	xrdPath         = "apis/sqlinstances/definition.yaml"

	networkID      = "e2e-db-test-network"
	composite      = "crossplane.io/composite"
	networkIDLabel = "networks.gcp.platform.upbound.io/network-id"
	externalName   = "crossplane.io/external-name"
	crn            = "crossplane.io/composition-resource-name"
)

func main() {
	tests := []metav1alpha1.CompositionTest{
		compositionTest("test-mysql-instance", "examples/mysql-xr.yaml",
			[]any{observedInstance("test-mysql-instance-dbinstance")},
			mysqlXR(),
			globalAddress("test-mysql-instance"),
			connection("test-mysql-instance"),
			databaseInstance("test-mysql-instance"),
			user("test-mysql-instance", "mysqlsecret", "-gcp-mysql-user"),
			database("test-mysql-instance"),
		),
		compositionTest("test-postgres-instance", "examples/postgres-xr.yaml",
			[]any{observedInstance("test-postgres-instance-dbinstance")},
			postgresXR(),
			user("test-postgres-instance", "postgresqlsecret", "-gcp-postgres-user"),
		),
		deletionOrderingTest("test-postgres-instance"),
	}
	if len(tests) == 0 { // an empty items list is not an error to up: the run just has fewer tests
		fmt.Fprintln(os.Stderr, "no tests generated")
		os.Exit(1)
	}
	out, err := yaml.Marshal(map[string]any{"items": tests})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

// star is the management policies ["*"] of any resource model.
func star[T ~string]() *[]T {
	return ptr.To([]T{"*"})
}

func labels(xr string) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{Labels: &map[string]string{composite: xr}}
}

func mysqlXR() platformgcpv1alpha1.SQLInstance {
	return sqlInstanceXR("test-mysql-instance", platformgcpv1alpha1.SQLInstanceSpecParametersEnginemysql, "8_0", "mysqlsecret")
}

func postgresXR() platformgcpv1alpha1.SQLInstance {
	return sqlInstanceXR("test-postgres-instance", platformgcpv1alpha1.SQLInstanceSpecParametersEnginepostgres, "13", "postgresqlsecret")
}

func sqlInstanceXR(name string, engine platformgcpv1alpha1.SQLInstanceSpecParametersEngine, version, secret string) platformgcpv1alpha1.SQLInstance {
	return platformgcpv1alpha1.SQLInstance{
		APIVersion: ptr.To(platformgcpv1alpha1.SQLInstanceAPIVersiongcpPlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformgcpv1alpha1.SQLInstanceKindSQLInstance),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name), Namespace: ptr.To("default")},
		Spec: &platformgcpv1alpha1.SQLInstanceSpec{
			Parameters: &platformgcpv1alpha1.SQLInstanceSpecParameters{
				Region:        ptr.To("us-west2"),
				Engine:        ptr.To(engine),
				EngineVersion: ptr.To(version),
				StorageGB:     ptr.To(10),
				NetworkRef:    &platformgcpv1alpha1.SQLInstanceSpecParametersNetworkRef{ID: ptr.To(networkID)},
				PasswordSecretRef: &platformgcpv1alpha1.SQLInstanceSpecParametersPasswordSecretRef{
					Name: ptr.To(secret),
					Key:  ptr.To("password"),
				},
				ManagementPolicies: star[platformgcpv1alpha1.SQLInstanceSpecParametersManagementPoliciesItem](),
				ProviderConfigName: ptr.To("default"),
			},
		},
	}
}

func globalAddress(xr string) computev1beta1.GlobalAddress {
	return computev1beta1.GlobalAddress{
		APIVersion: ptr.To(computev1beta1.GlobalAddressAPIVersioncomputeGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(computev1beta1.GlobalAddressKindGlobalAddress),
		Metadata:   labels(xr),
		Spec: &computev1beta1.GlobalAddressSpec{
			ManagementPolicies: star[computev1beta1.GlobalAddressSpecManagementPoliciesItem](),
			ForProvider: &computev1beta1.GlobalAddressSpecForProvider{
				Address:      ptr.To("10.205.0.0"),
				AddressType:  ptr.To("INTERNAL"),
				PrefixLength: ptr.To(float32(16)),
				Purpose:      ptr.To("VPC_PEERING"),
				NetworkSelector: &computev1beta1.GlobalAddressSpecForProviderNetworkSelector{
					MatchLabels: &map[string]string{networkIDLabel: networkID},
				},
			},
			ProviderConfigRef: &computev1beta1.GlobalAddressSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To("default")},
		},
	}
}

func connection(xr string) servicenetworkingv1beta1.Connection {
	return servicenetworkingv1beta1.Connection{
		APIVersion: ptr.To(servicenetworkingv1beta1.ConnectionAPIVersionservicenetworkingGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(servicenetworkingv1beta1.ConnectionKindConnection),
		Metadata:   labels(xr),
		Spec: &servicenetworkingv1beta1.ConnectionSpec{
			ManagementPolicies: star[servicenetworkingv1beta1.ConnectionSpecManagementPoliciesItem](),
			ForProvider: &servicenetworkingv1beta1.ConnectionSpecForProvider{
				ReservedPeeringRangesSelector: &servicenetworkingv1beta1.ConnectionSpecForProviderReservedPeeringRangesSelector{
					MatchControllerRef: ptr.To(true),
				},
				Service:              ptr.To("servicenetworking.googleapis.com"),
				UpdateOnCreationFail: ptr.To(true),
				NetworkSelector: &servicenetworkingv1beta1.ConnectionSpecForProviderNetworkSelector{
					MatchLabels: &map[string]string{networkIDLabel: networkID},
				},
			},
			ProviderConfigRef: &servicenetworkingv1beta1.ConnectionSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To("default")},
		},
	}
}

func databaseInstance(xr string) sqlv1beta1.DatabaseInstance {
	return sqlv1beta1.DatabaseInstance{
		APIVersion: ptr.To(sqlv1beta1.DatabaseInstanceAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.DatabaseInstanceKindDatabaseInstance),
		Metadata:   labels(xr),
		Spec: &sqlv1beta1.DatabaseInstanceSpec{
			ManagementPolicies: star[sqlv1beta1.DatabaseInstanceSpecManagementPoliciesItem](),
			ForProvider: &sqlv1beta1.DatabaseInstanceSpecForProvider{
				Region:             ptr.To("us-west2"),
				DeletionProtection: ptr.To(false),
				DatabaseVersion:    ptr.To("MYSQL_8_0"),
				Settings: &sqlv1beta1.DatabaseInstanceSpecForProviderSettings{
					DiskSize: ptr.To(float32(10)),
					Tier:     ptr.To("db-f1-micro"),
					IPConfiguration: &sqlv1beta1.DatabaseInstanceSpecForProviderSettingsIPConfiguration{
						Ipv4Enabled: ptr.To(false),
						PrivateNetworkRef: &sqlv1beta1.DatabaseInstanceSpecForProviderSettingsIPConfigurationPrivateNetworkRef{
							Name: ptr.To(networkID),
						},
					},
				},
			},
			ProviderConfigRef: &sqlv1beta1.DatabaseInstanceSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To("default")},
		},
	}
}

// user is a plain map, not a typed User: the connection secret's name embeds the XR uid, which the
// test renderer assigns, so it is asserted by its suffix with an expression key, and a typed model
// can't carry one.
func user(xr, secret, secretSuffix string) map[string]any {
	meta := labels(xr)
	meta.Annotations = &map[string]string{externalName: "upbounduser"}
	meta.Namespace = ptr.To("default") // the namespace the connection secret is written to
	typed := sqlv1beta1.User{
		APIVersion: ptr.To(sqlv1beta1.UserAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.UserKindUser),
		Metadata:   meta,
		Spec: &sqlv1beta1.UserSpec{
			ManagementPolicies: star[sqlv1beta1.UserSpecManagementPoliciesItem](),
			ForProvider: &sqlv1beta1.UserSpecForProvider{
				InstanceSelector: &sqlv1beta1.UserSpecForProviderInstanceSelector{MatchControllerRef: ptr.To(true)},
				PasswordSecretRef: &sqlv1beta1.UserSpecForProviderPasswordSecretRef{
					Name: ptr.To(secret),
					Key:  ptr.To("password"),
				},
			},
			ProviderConfigRef: &sqlv1beta1.UserSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To("default")},
		},
	}
	var m map[string]any
	bs, err := json.Marshal(typed)
	if err == nil {
		err = json.Unmarshal(bs, &m)
	}
	if err != nil {
		panic(fmt.Sprintf("converting User: %v", err))
	}
	m["spec"].(map[string]any)["writeConnectionSecretToRef"] = map[string]any{
		"(ends_with(name, '" + secretSuffix + "'))": true,
	}
	return m
}

func database(xr string) sqlv1beta1.Database {
	meta := labels(xr)
	meta.Annotations = &map[string]string{externalName: "upbound"}
	return sqlv1beta1.Database{
		APIVersion: ptr.To(sqlv1beta1.DatabaseAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.DatabaseKindDatabase),
		Metadata:   meta,
		Spec: &sqlv1beta1.DatabaseSpec{
			ManagementPolicies: star[sqlv1beta1.DatabaseSpecManagementPoliciesItem](),
			ForProvider: &sqlv1beta1.DatabaseSpecForProvider{
				InstanceSelector: &sqlv1beta1.DatabaseSpecForProviderInstanceSelector{MatchControllerRef: ptr.To(true)},
			},
			ProviderConfigRef: &sqlv1beta1.DatabaseSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To("default")},
		},
	}
}

// observedInstance mocks the DatabaseInstance the provider reports, the source of the private IP address.
func observedInstance(name string) sqlv1beta1.DatabaseInstance {
	return sqlv1beta1.DatabaseInstance{
		APIVersion: ptr.To(sqlv1beta1.DatabaseInstanceAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.DatabaseInstanceKindDatabaseInstance),
		Metadata: &metav1.ObjectMeta{
			Name:        ptr.To(name),
			Namespace:   ptr.To("default"),
			Annotations: &map[string]string{crn: "DBInstance"},
		},
		Spec: &sqlv1beta1.DatabaseInstanceSpec{
			ForProvider: &sqlv1beta1.DatabaseInstanceSpecForProvider{Region: ptr.To("us-west2")},
		},
		Status: &sqlv1beta1.DatabaseInstanceStatus{
			AtProvider: &sqlv1beta1.DatabaseInstanceStatusAtProvider{PrivateIPAddress: ptr.To("10.205.0.2")},
		},
	}
}

// observedMeta is the metadata of an observed resource of the XR xr: Crossplane names it after the XR
// and the composition resource name, and the Usages refer to it by that name.
func observedMeta(xr, resName string) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{
		Name:        ptr.To(observedName(xr, resName)),
		Namespace:   ptr.To("default"),
		Annotations: &map[string]string{crn: resName},
	}
}

func observedName(xr, resName string) string {
	return xr + "-" + strings.ToLower(resName)
}

// deletionOrderingTest shows that once the instance, the user and the database are observed, the
// instance is guarded by a Usage per dependent, so it is deleted last. Each observed resource has
// its own name, so each reference is shown to point at the right resource.
func deletionOrderingTest(xr string) metav1alpha1.CompositionTest {
	observed := []any{
		sqlv1beta1.DatabaseInstance{
			APIVersion: ptr.To(sqlv1beta1.DatabaseInstanceAPIVersionsqlGcpMUpboundIoV1Beta1),
			Kind:       ptr.To(sqlv1beta1.DatabaseInstanceKindDatabaseInstance),
			Metadata:   observedMeta(xr, "DBInstance"),
			Spec: &sqlv1beta1.DatabaseInstanceSpec{
				ForProvider: &sqlv1beta1.DatabaseInstanceSpecForProvider{Region: ptr.To("us-west2")},
			},
			Status: &sqlv1beta1.DatabaseInstanceStatus{
				AtProvider: &sqlv1beta1.DatabaseInstanceStatusAtProvider{PrivateIPAddress: ptr.To("10.205.0.2")},
			},
		},
		sqlv1beta1.User{
			APIVersion: ptr.To(sqlv1beta1.UserAPIVersionsqlGcpMUpboundIoV1Beta1),
			Kind:       ptr.To(sqlv1beta1.UserKindUser),
			Metadata:   observedMeta(xr, "DatabaseUser"),
			Spec: &sqlv1beta1.UserSpec{
				ForProvider: &sqlv1beta1.UserSpecForProvider{
					InstanceSelector: &sqlv1beta1.UserSpecForProviderInstanceSelector{MatchControllerRef: ptr.To(true)},
				},
			},
		},
		sqlv1beta1.Database{
			APIVersion: ptr.To(sqlv1beta1.DatabaseAPIVersionsqlGcpMUpboundIoV1Beta1),
			Kind:       ptr.To(sqlv1beta1.DatabaseKindDatabase),
			Metadata:   observedMeta(xr, "UpboundDatabase"),
			Spec: &sqlv1beta1.DatabaseSpec{
				ForProvider: &sqlv1beta1.DatabaseSpecForProvider{
					InstanceSelector: &sqlv1beta1.DatabaseSpecForProviderInstanceSelector{MatchControllerRef: ptr.To(true)},
				},
			},
		},
	}
	var asserts []any
	for _, by := range []struct{ resName, kind string }{{"DatabaseUser", "User"}, {"UpboundDatabase", "Database"}} {
		asserts = append(asserts, usage(xr, by.resName, by.kind))
	}
	return compositionTest("deletion-ordering-usages", "examples/postgres-xr.yaml", observed, asserts...)
}

// usage is the Usage that keeps the instance until the resource resName of kind is deleted; the
// whole spec is asserted so no field can go missing.
func usage(xr, resName, kind string) map[string]any {
	return map[string]any{
		"apiVersion": "protection.crossplane.io/v1beta1",
		"kind":       "Usage",
		"metadata":   map[string]any{"annotations": map[string]any{crn: "usage-DBInstance-by-" + resName}},
		"spec": map[string]any{
			"replayDeletion": true,
			"reason":         "DBInstance must stay until " + resName + " is deleted",
			"of": map[string]any{
				"apiVersion":  "sql.gcp.m.upbound.io/v1beta1",
				"kind":        "DatabaseInstance",
				"resourceRef": map[string]any{"name": observedName(xr, "DBInstance")},
			},
			"by": map[string]any{
				"apiVersion":  "sql.gcp.m.upbound.io/v1beta1",
				"kind":        kind,
				"resourceRef": map[string]any{"name": observedName(xr, resName)},
			},
		},
	}
}

// compositionTest renders the shipped example xrPath; observed holds the mocked observed resources.
func compositionTest(name, xrPath string, observed []any, asserts ...any) metav1alpha1.CompositionTest {
	ar := resourcesToItems[metav1alpha1.CompositionTestSpecAssertResourcesItem](asserts...)
	obs := resourcesToItems[metav1alpha1.CompositionTestSpecObservedResourcesItem](observed...)
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			AssertResources:   &ar,
			CompositionPath:   ptr.To(compositionPath),
			XrPath:            ptr.To(xrPath),
			XrdPath:           ptr.To(xrdPath),
			TimeoutSeconds:    ptr.To(60),
			Validate:          ptr.To(false),
			ObservedResources: &obs,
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
