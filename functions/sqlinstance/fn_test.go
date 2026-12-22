package main

import (
	"context"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

const (
	testUID = "uid-0001"
	// instanceRunning is an observed DBInstance with a private IP address.
	instanceRunning = `{"apiVersion":"sql.gcp.m.upbound.io/v1beta1","kind":"DatabaseInstance","status":{"atProvider":{"privateIpAddress":"10.205.0.2","serverCaCert":[{"cert":"CERT"}]}}}`
	// instanceCreating is an observed DBInstance that is not running yet.
	instanceCreating = `{"apiVersion":"sql.gcp.m.upbound.io/v1beta1","kind":"DatabaseInstance","status":{"atProvider":{}}}`
	anyResource      = `{"apiVersion":"sql.gcp.m.upbound.io/v1beta1","kind":"X"}`
)

func xrJSON(uid, params string) string {
	meta := `{"name":"db","namespace":"ns"`
	if uid != "" {
		meta += `,"uid":"` + uid + `"`
	}
	return `{"apiVersion":"gcp.platform.upbound.io/v1alpha1","kind":"SQLInstance","metadata":` + meta + `},"spec":{"parameters":` + params + `}}`
}

const fullParams = `{"region":"us-west2","engine":"postgres","engineVersion":"13","storageGB":10,"networkRef":{"id":"net"},"passwordSecretRef":{"name":"pw","key":"password"}}`

func run(t *testing.T, xr string, observed map[string]*fnv1.Resource) *fnv1.RunFunctionResponse {
	t.Helper()
	req := &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{
			Composite: &fnv1.Resource{Resource: resource.MustStructJSON(xr)},
			Resources: observed,
		},
	}
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

func names(rsp *fnv1.RunFunctionResponse) []string {
	var got []string
	for n := range rsp.GetDesired().GetResources() {
		got = append(got, n)
	}
	slices.Sort(got)
	return got
}

func desired(t *testing.T, rsp *fnv1.RunFunctionResponse, name string) map[string]any {
	t.Helper()
	r, ok := rsp.GetDesired().GetResources()[name]
	if !ok {
		t.Fatalf("%s: not composed", name)
	}
	return r.GetResource().AsMap()
}

func obs(js string) *fnv1.Resource { return &fnv1.Resource{Resource: resource.MustStructJSON(js)} }

func TestComposedSet(t *testing.T) {
	base := []string{"DBInstance", "PrivateConnection", "PrivateIPAddress", "connection-secret"}
	cases := map[string]struct {
		observed map[string]*fnv1.Resource
		want     []string
	}{
		"NothingObserved":    {nil, base},
		"InstanceCreating":   {map[string]*fnv1.Resource{"DBInstance": obs(instanceCreating)}, base},
		"InstanceRunning":    {map[string]*fnv1.Resource{"DBInstance": obs(instanceRunning)}, append([]string{"DatabaseUser", "UpboundDatabase"}, base...)},
		"UserKept":           {map[string]*fnv1.Resource{"DatabaseUser": obs(anyResource)}, append([]string{"DatabaseUser"}, base...)},
		"DatabaseKept":       {map[string]*fnv1.Resource{"UpboundDatabase": obs(anyResource)}, append([]string{"UpboundDatabase"}, base...)},
		"InstanceNotRunning": {map[string]*fnv1.Resource{"DBInstance": obs(instanceCreating), "DatabaseUser": obs(anyResource)}, append([]string{"DatabaseUser", "usage-DBInstance-by-DatabaseUser"}, base...)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(testUID, fullParams), tc.observed)
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if got := names(rsp); !slices.Equal(got, want) {
				t.Errorf("desired resources: want %v, got %v", want, got)
			}
			if len(rsp.GetDesired().GetComposite().GetResource().AsMap()) != 0 {
				t.Errorf("the XR got desired state: %v", rsp.GetDesired().GetComposite())
			}
			if len(rsp.GetConditions()) != 0 {
				t.Errorf("conditions set: %v", rsp.GetConditions())
			}
			for n, r := range rsp.GetDesired().GetResources() {
				if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
					t.Errorf("%s: Ready set, want unset", n)
				}
			}
		})
	}
}

func TestResources(t *testing.T) {
	rsp := run(t, xrJSON(testUID, fullParams), map[string]*fnv1.Resource{"DBInstance": obs(instanceRunning)})
	selector := map[string]any{"matchLabels": map[string]any{networkIDLabel: "net"}}
	policies := []any{"*"}
	cfg := map[string]any{"kind": "ProviderConfig", "name": "default"}
	want := map[string]map[string]any{
		"PrivateIPAddress": {
			"apiVersion": "compute.gcp.m.upbound.io/v1beta1", "kind": "GlobalAddress",
			"spec": map[string]any{
				"managementPolicies": policies, "providerConfigRef": cfg,
				"forProvider": map[string]any{
					"address": "10.205.0.0", "addressType": "INTERNAL", "prefixLength": float64(16),
					"purpose": "VPC_PEERING", "networkSelector": selector,
				},
			},
		},
		"PrivateConnection": {
			"apiVersion": "servicenetworking.gcp.m.upbound.io/v1beta1", "kind": "Connection",
			"spec": map[string]any{
				"managementPolicies": policies, "providerConfigRef": cfg,
				"forProvider": map[string]any{
					"reservedPeeringRangesSelector": map[string]any{"matchControllerRef": true},
					"service":                       "servicenetworking.googleapis.com",
					"updateOnCreationFail":          true,
					"networkSelector":               selector,
				},
			},
		},
		"DBInstance": {
			"apiVersion": "sql.gcp.m.upbound.io/v1beta1", "kind": "DatabaseInstance",
			"spec": map[string]any{
				"managementPolicies": policies, "providerConfigRef": cfg,
				"forProvider": map[string]any{
					"region": "us-west2", "deletionProtection": false, "databaseVersion": "POSTGRES_13",
					"settings": map[string]any{
						"diskSize": float64(10), "tier": "db-f1-micro",
						"ipConfiguration": map[string]any{
							"ipv4Enabled":       false,
							"privateNetworkRef": map[string]any{"name": "net", "namespace": "ns"},
						},
					},
				},
			},
		},
		"DatabaseUser": {
			"apiVersion": "sql.gcp.m.upbound.io/v1beta1", "kind": "User",
			"metadata": map[string]any{"annotations": map[string]any{externalNameAnnKey: "upbounduser"}},
			"spec": map[string]any{
				"managementPolicies": policies, "providerConfigRef": cfg,
				"writeConnectionSecretToRef": map[string]any{"name": testUID + "-gcp-postgres-user"},
				"forProvider": map[string]any{
					"instanceSelector":  map[string]any{"matchControllerRef": true},
					"passwordSecretRef": map[string]any{"name": "pw", "key": "password"},
				},
			},
		},
		"UpboundDatabase": {
			"apiVersion": "sql.gcp.m.upbound.io/v1beta1", "kind": "Database",
			"metadata": map[string]any{"annotations": map[string]any{externalNameAnnKey: "upbound"}},
			"spec": map[string]any{
				"managementPolicies": policies, "providerConfigRef": cfg,
				"forProvider": map[string]any{"instanceSelector": map[string]any{"matchControllerRef": true}},
			},
		},
		"connection-secret": {
			"apiVersion": "v1", "kind": "Secret", "type": "connection.crossplane.io/v1alpha1",
			"metadata": map[string]any{
				"name": "db-connection", "namespace": "ns",
				"labels": map[string]any{"crossplane.io/composite": "db"},
			},
			"data": map[string]any{},
		},
	}
	for name, w := range want {
		if diff := cmp.Diff(w, desired(t, rsp, name)); diff != "" {
			t.Errorf("%s: -want, +got:\n%s", name, diff)
		}
	}
	if got := names(rsp); len(got) != len(want) {
		t.Errorf("desired resources: got %v", got)
	}
}

func TestParameters(t *testing.T) {
	cases := map[string]struct {
		uid         string
		params      string
		wantVersion string
		wantConfig  map[string]any
		wantPol     []any
		wantUser    string
	}{
		"MySQLCustomConfigAndPolicies": {
			uid:         testUID,
			params:      `{"region":"r","engine":"mysql","engineVersion":"8_0","storageGB":20,"networkRef":{"id":"net"},"passwordSecretRef":{"name":"pw","key":"k"},"providerConfigName":"other","managementPolicies":["Observe","Create"]}`,
			wantVersion: "MYSQL_8_0",
			wantConfig:  map[string]any{"kind": "ProviderConfig", "name": "other"},
			wantPol:     []any{"Observe", "Create"},
			wantUser:    testUID + "-gcp-mysql-user",
		},
		"EmptyProviderConfigAndPoliciesDefault": {
			uid:         testUID,
			params:      `{"region":"r","engine":"postgres","engineVersion":"15","storageGB":20,"networkRef":{"id":"net"},"passwordSecretRef":{"name":"pw","key":"k"},"providerConfigName":"","managementPolicies":[]}`,
			wantVersion: "POSTGRES_15",
			wantConfig:  map[string]any{"kind": "ProviderConfig", "name": "default"},
			wantPol:     []any{"*"},
			wantUser:    testUID + "-gcp-postgres-user",
		},
		"NoUIDUsesName": {
			params:      fullParams,
			wantVersion: "POSTGRES_13",
			wantConfig:  map[string]any{"kind": "ProviderConfig", "name": "default"},
			wantPol:     []any{"*"},
			wantUser:    "db-gcp-postgres-user",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(tc.uid, tc.params), map[string]*fnv1.Resource{"DBInstance": obs(instanceRunning)})
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			for n := range rsp.GetDesired().GetResources() {
				if n == "connection-secret" {
					continue
				}
				spec := desired(t, rsp, n)["spec"].(map[string]any)
				if diff := cmp.Diff(tc.wantConfig, spec["providerConfigRef"]); diff != "" {
					t.Errorf("%s: providerConfigRef -want, +got:\n%s", n, diff)
				}
				if diff := cmp.Diff(tc.wantPol, spec["managementPolicies"]); diff != "" {
					t.Errorf("%s: managementPolicies -want, +got:\n%s", n, diff)
				}
			}
			fp := desired(t, rsp, "DBInstance")["spec"].(map[string]any)["forProvider"].(map[string]any)
			if fp["databaseVersion"] != tc.wantVersion {
				t.Errorf("databaseVersion: want %s, got %v", tc.wantVersion, fp["databaseVersion"])
			}
			user := desired(t, rsp, "DatabaseUser")["spec"].(map[string]any)["writeConnectionSecretToRef"].(map[string]any)
			if user["name"] != tc.wantUser {
				t.Errorf("connection secret name: want %s, got %v", tc.wantUser, user["name"])
			}
		})
	}
}

func TestConnectionSecret(t *testing.T) {
	// A Secret's data is base64 on the wire; the user's password connection
	// detail is passed through as it arrives.
	user := &fnv1.Resource{
		Resource:          resource.MustStructJSON(anyResource),
		ConnectionDetails: map[string][]byte{"password": []byte("hunter2")},
	}
	cases := map[string]struct {
		observed map[string]*fnv1.Resource
		want     map[string]any
	}{
		"InstanceOnly": {
			observed: map[string]*fnv1.Resource{"DBInstance": obs(instanceRunning)},
			want:     map[string]any{},
		},
		"UserOnly": {
			observed: map[string]*fnv1.Resource{"DatabaseUser": user},
			want:     map[string]any{},
		},
		"InstanceAndUser": {
			observed: map[string]*fnv1.Resource{"DBInstance": obs(instanceRunning), "DatabaseUser": user},
			want: map[string]any{
				"host":                    "MTAuMjA1LjAuMg==", // 10.205.0.2
				"serverCACertificateCert": "Q0VSVA==",         // CERT
				"username":                "dXBib3VuZHVzZXI=", // upbounduser
				"password":                "aHVudGVyMg==",     // hunter2
			},
		},
		"InstanceNotRunningUserWithoutPassword": {
			observed: map[string]*fnv1.Resource{
				"DBInstance":   obs(instanceCreating),
				"DatabaseUser": obs(anyResource),
			},
			want: map[string]any{
				"host": "", "serverCACertificateCert": "",
				"username": "dXBib3VuZHVzZXI=", "password": "",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(testUID, fullParams), tc.observed)
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			got := desired(t, rsp, "connection-secret")["data"]
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("data -want, +got:\n%s", diff)
			}
		})
	}
}

func TestMissingParameters(t *testing.T) {
	cases := map[string]struct {
		params string
		want   string
	}{
		"Nothing": {
			params: `{}`,
			want:   "spec.parameters is missing required field(s): region, storageGB, networkRef.id, passwordSecretRef.name, passwordSecretRef.key",
		},
		"NetworkAndKey": {
			params: `{"region":"r","storageGB":10,"networkRef":{},"passwordSecretRef":{"name":"pw"}}`,
			want:   "spec.parameters is missing required field(s): networkRef.id, passwordSecretRef.key",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(testUID, tc.params), nil)
			if got := fatals(rsp); len(got) != 1 || got[0] != tc.want {
				t.Errorf("fatal results: want [%s], got %q", tc.want, got)
			}
			if n := len(rsp.GetDesired().GetResources()); n != 0 {
				t.Errorf("desired resources: want none, got %d", n)
			}
		})
	}
}

func TestDeletionOrderingUsages(t *testing.T) {
	named := func(kind, name string) *fnv1.Resource {
		return obs(`{"apiVersion":"sql.gcp.m.upbound.io/v1beta1","kind":"` + kind + `","metadata":{"name":"` + name + `"}}`)
	}
	instance := obs(`{"apiVersion":"sql.gcp.m.upbound.io/v1beta1","kind":"DatabaseInstance","metadata":{"name":"db-instance"},"status":{"atProvider":{"privateIpAddress":"10.205.0.2"}}}`)
	user := named("User", "db-user")
	database := named("Database", "db-database")
	usage := func(byName, byKind, by string) map[string]any {
		return map[string]any{
			"apiVersion": "protection.crossplane.io/v1beta1", "kind": "Usage",
			"spec": map[string]any{
				"replayDeletion": true,
				"reason":         "DBInstance must stay until " + byName + " is deleted",
				"of": map[string]any{
					"apiVersion": "sql.gcp.m.upbound.io/v1beta1", "kind": "DatabaseInstance",
					"resourceRef": map[string]any{"name": "db-instance"},
				},
				"by": map[string]any{
					"apiVersion": "sql.gcp.m.upbound.io/v1beta1", "kind": byKind,
					"resourceRef": map[string]any{"name": by},
				},
			},
		}
	}
	userUsage := usage("DatabaseUser", "User", "db-user")
	databaseUsage := usage("UpboundDatabase", "Database", "db-database")

	cases := map[string]struct {
		observed map[string]*fnv1.Resource
		want     map[string]map[string]any
	}{
		"NothingObserved":           {nil, nil},
		"InstanceOnly":              {map[string]*fnv1.Resource{"DBInstance": instance}, nil},
		"DependentsWithoutInstance": {map[string]*fnv1.Resource{"DatabaseUser": user, "UpboundDatabase": database}, nil},
		"InstanceAndUser": {
			map[string]*fnv1.Resource{"DBInstance": instance, "DatabaseUser": user},
			map[string]map[string]any{"usage-DBInstance-by-DatabaseUser": userUsage},
		},
		"InstanceAndDatabase": {
			map[string]*fnv1.Resource{"DBInstance": instance, "UpboundDatabase": database},
			map[string]map[string]any{"usage-DBInstance-by-UpboundDatabase": databaseUsage},
		},
		"All": {
			map[string]*fnv1.Resource{"DBInstance": instance, "DatabaseUser": user, "UpboundDatabase": database},
			map[string]map[string]any{
				"usage-DBInstance-by-DatabaseUser":    userUsage,
				"usage-DBInstance-by-UpboundDatabase": databaseUsage,
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, xrJSON(testUID, fullParams), tc.observed)
			if f := fatals(rsp); len(f) != 0 {
				t.Fatalf("fatal results: %q", f)
			}
			got := map[string]map[string]any{}
			for n, r := range rsp.GetDesired().GetResources() {
				if r.GetResource().AsMap()["kind"] == "Usage" {
					got[n] = r.GetResource().AsMap()
				}
			}
			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("usages -want, +got:\n%s", diff)
			}
		})
	}
}
