package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"

	metacorev1 "dev.upbound.io/models/io/k8s/core/meta/v1"
	corev1 "dev.upbound.io/models/io/k8s/core/v1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	computev1beta1 "dev.upbound.io/models/io/upbound/m/gcp/compute/v1beta1"
	servicenetworkingv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/servicenetworking/v1beta1"
	sqlv1beta1 "dev.upbound.io/models/io/upbound/m/gcp/sql/v1beta1"
)

const (
	networkIDLabel     = "networks.gcp.platform.upbound.io/network-id"
	compositeLabel     = "crossplane.io/composite"
	externalNameAnnKey = "crossplane.io/external-name"

	connectionSecretType = "connection.crossplane.io/v1alpha1"
	databaseUserName     = "upbounduser"
	databaseName         = "upbound"
)

// policies converts the management policies to a model's enum type, which
// differs per kind.
func policies[T ~string](p *parameters) *[]T {
	out := make([]T, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		out[i] = T(m)
	}
	return &out
}

// externalName is the metadata of a composed resource that adopts a fixed
// external name. Crossplane adds the composition-resource-name annotation from
// the desired resources' keys.
func externalName(name string) *metav1.ObjectMeta {
	return &metav1.ObjectMeta{Annotations: &map[string]string{externalNameAnnKey: name}}
}

func globalAddress(p *parameters) *computev1beta1.GlobalAddress {
	return &computev1beta1.GlobalAddress{
		APIVersion: ptr.To(computev1beta1.GlobalAddressAPIVersioncomputeGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(computev1beta1.GlobalAddressKindGlobalAddress),
		Spec: &computev1beta1.GlobalAddressSpec{
			ManagementPolicies: policies[computev1beta1.GlobalAddressSpecManagementPoliciesItem](p),
			ProviderConfigRef: &computev1beta1.GlobalAddressSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.providerConfigName),
			},
			ForProvider: &computev1beta1.GlobalAddressSpecForProvider{
				Address:      ptr.To("10.205.0.0"),
				AddressType:  ptr.To("INTERNAL"),
				PrefixLength: ptr.To[float32](16),
				Purpose:      ptr.To("VPC_PEERING"),
				NetworkSelector: &computev1beta1.GlobalAddressSpecForProviderNetworkSelector{
					MatchLabels: &map[string]string{networkIDLabel: p.networkID},
				},
			},
		},
	}
}

func privateConnection(p *parameters) *servicenetworkingv1beta1.Connection {
	return &servicenetworkingv1beta1.Connection{
		APIVersion: ptr.To(servicenetworkingv1beta1.ConnectionAPIVersionservicenetworkingGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(servicenetworkingv1beta1.ConnectionKindConnection),
		Spec: &servicenetworkingv1beta1.ConnectionSpec{
			ManagementPolicies: policies[servicenetworkingv1beta1.ConnectionSpecManagementPoliciesItem](p),
			ProviderConfigRef: &servicenetworkingv1beta1.ConnectionSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.providerConfigName),
			},
			ForProvider: &servicenetworkingv1beta1.ConnectionSpecForProvider{
				ReservedPeeringRangesSelector: &servicenetworkingv1beta1.ConnectionSpecForProviderReservedPeeringRangesSelector{
					MatchControllerRef: ptr.To(true),
				},
				Service:              ptr.To("servicenetworking.googleapis.com"),
				UpdateOnCreationFail: ptr.To(true),
				NetworkSelector: &servicenetworkingv1beta1.ConnectionSpecForProviderNetworkSelector{
					MatchLabels: &map[string]string{networkIDLabel: p.networkID},
				},
			},
		},
	}
}

func dbInstance(p *parameters) *sqlv1beta1.DatabaseInstance {
	network := &sqlv1beta1.DatabaseInstanceSpecForProviderSettingsIPConfigurationPrivateNetworkRef{
		Name: ptr.To(p.networkID),
	}
	if p.namespace != "" {
		network.Namespace = ptr.To(p.namespace)
	}
	return &sqlv1beta1.DatabaseInstance{
		APIVersion: ptr.To(sqlv1beta1.DatabaseInstanceAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.DatabaseInstanceKindDatabaseInstance),
		Spec: &sqlv1beta1.DatabaseInstanceSpec{
			ManagementPolicies: policies[sqlv1beta1.DatabaseInstanceSpecManagementPoliciesItem](p),
			ProviderConfigRef: &sqlv1beta1.DatabaseInstanceSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.providerConfigName),
			},
			ForProvider: &sqlv1beta1.DatabaseInstanceSpecForProvider{
				Region:             ptr.To(p.region),
				DeletionProtection: ptr.To(false),
				DatabaseVersion:    ptr.To(p.databaseVersion()),
				Settings: &sqlv1beta1.DatabaseInstanceSpecForProviderSettings{
					DiskSize: ptr.To(float32(p.storageGB)),
					Tier:     ptr.To("db-f1-micro"),
					IPConfiguration: &sqlv1beta1.DatabaseInstanceSpecForProviderSettingsIPConfiguration{
						Ipv4Enabled:       ptr.To(false),
						PrivateNetworkRef: network,
					},
				},
			},
		},
	}
}

func databaseUser(p *parameters) *sqlv1beta1.User {
	return &sqlv1beta1.User{
		APIVersion: ptr.To(sqlv1beta1.UserAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.UserKindUser),
		Metadata:   externalName(databaseUserName),
		Spec: &sqlv1beta1.UserSpec{
			ManagementPolicies: policies[sqlv1beta1.UserSpecManagementPoliciesItem](p),
			ProviderConfigRef: &sqlv1beta1.UserSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.providerConfigName),
			},
			WriteConnectionSecretToRef: &sqlv1beta1.UserSpecWriteConnectionSecretToRef{
				Name: ptr.To(p.connectionSecretName("user")),
			},
			ForProvider: &sqlv1beta1.UserSpecForProvider{
				InstanceSelector: &sqlv1beta1.UserSpecForProviderInstanceSelector{MatchControllerRef: ptr.To(true)},
				PasswordSecretRef: &sqlv1beta1.UserSpecForProviderPasswordSecretRef{
					Name: ptr.To(p.passwordSecretName),
					Key:  ptr.To(p.passwordSecretKey),
				},
			},
		},
	}
}

func upboundDatabase(p *parameters) *sqlv1beta1.Database {
	return &sqlv1beta1.Database{
		APIVersion: ptr.To(sqlv1beta1.DatabaseAPIVersionsqlGcpMUpboundIoV1Beta1),
		Kind:       ptr.To(sqlv1beta1.DatabaseKindDatabase),
		Metadata:   externalName(databaseName),
		Spec: &sqlv1beta1.DatabaseSpec{
			ManagementPolicies: policies[sqlv1beta1.DatabaseSpecManagementPoliciesItem](p),
			ProviderConfigRef: &sqlv1beta1.DatabaseSpecProviderConfigRef{
				Kind: ptr.To("ProviderConfig"),
				Name: ptr.To(p.providerConfigName),
			},
			ForProvider: &sqlv1beta1.DatabaseSpecForProvider{
				InstanceSelector: &sqlv1beta1.DatabaseSpecForProviderInstanceSelector{MatchControllerRef: ptr.To(true)},
			},
		},
	}
}

// connectionSecret is composed as a Secret, because a namespaced XR has no
// composite connection details. data is empty until the instance and the user
// are both observed.
func connectionSecret(p *parameters, data map[string][]byte) *corev1.Secret {
	meta := &metacorev1.ObjectMeta{
		Name:   ptr.To(p.name + "-connection"),
		Labels: &map[string]string{compositeLabel: p.name},
	}
	if p.namespace != "" {
		meta.Namespace = ptr.To(p.namespace)
	}
	if data == nil {
		data = map[string][]byte{}
	}
	return &corev1.Secret{
		APIVersion: ptr.To(corev1.SecretAPIVersionV1),
		Kind:       ptr.To(corev1.SecretKindSecret),
		Metadata:   meta,
		Type:       ptr.To(connectionSecretType),
		Data:       &data,
	}
}

// usageName is the composition resource name of the Usage that keeps the
// instance until by is deleted.
func usageName(by resource.Name) resource.Name {
	return resource.Name("usage-" + keyDBInstance + "-by-" + string(by))
}

// usage keeps the observed instance until the observed resource that depends on
// it is deleted. It has no generated model, so it is a plain map.
func usage(of, by *composed.Unstructured, byName resource.Name) map[string]any {
	return map[string]any{
		"apiVersion": "protection.crossplane.io/v1beta1",
		"kind":       "Usage",
		"spec": map[string]any{
			"replayDeletion": true,
			"reason":         keyDBInstance + " must stay until " + string(byName) + " is deleted",
			"of": map[string]any{
				"apiVersion":  of.GetAPIVersion(),
				"kind":        of.GetKind(),
				"resourceRef": map[string]any{"name": of.GetName()},
			},
			"by": map[string]any{
				"apiVersion":  by.GetAPIVersion(),
				"kind":        by.GetKind(),
				"resourceRef": map[string]any{"name": by.GetName()},
			},
		},
	}
}
