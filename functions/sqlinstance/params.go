package main

import (
	"fmt"
	"strings"

	"github.com/crossplane/function-sdk-go/errors"

	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

// The composition resource names this function emits.
const (
	keyPrivateIPAddress  = "PrivateIPAddress"
	keyPrivateConnection = "PrivateConnection"
	keyDBInstance        = "DBInstance"
	keyDatabaseUser      = "DatabaseUser"
	keyUpboundDatabase   = "UpboundDatabase"
	keyConnectionSecret  = "connection-secret"
)

// parameters are the XR's spec.parameters, with defaults applied.
type parameters struct {
	// name, namespace and uid identify the XR.
	name      string
	namespace string
	uid       string

	region             string
	engine             string
	engineVersion      string
	storageGB          int
	networkID          string
	passwordSecretName string
	passwordSecretKey  string

	providerConfigName string
	managementPolicies []string
}

// connectionSecretName is the name of the connection secret the database
// user writes, which is derived from the XR's uid (or its name without one).
func (p *parameters) connectionSecretName(suffix string) string {
	id := p.uid
	if id == "" {
		id = p.name
	}
	return fmt.Sprintf("%s-gcp-%s-%s", id, p.engine, suffix)
}

// databaseVersion is the Cloud SQL version, e.g. POSTGRES_13.
func (p *parameters) databaseVersion() string {
	return strings.ToUpper(p.engine + "_" + p.engineVersion)
}

// none renders an unset optional field the way the composition always has.
func none(s *string) string {
	if s == nil {
		return "None"
	}
	return *s
}

func parseParameters(xr *platformgcpv1alpha1.SQLInstance) (*parameters, error) {
	var in platformgcpv1alpha1.SQLInstanceSpecParameters
	if xr.Spec != nil && xr.Spec.Parameters != nil {
		in = *xr.Spec.Parameters
	}
	p := &parameters{providerConfigName: "default"}
	if m := xr.Metadata; m != nil {
		if m.Name != nil {
			p.name = *m.Name
		}
		if m.Namespace != nil {
			p.namespace = *m.Namespace
		}
		if m.UID != nil {
			p.uid = *m.UID
		}
	}

	// The XRD requires these; a missing one is reported rather than composed.
	var missing []string
	if in.Region == nil {
		missing = append(missing, "region")
	} else {
		p.region = *in.Region
	}
	if in.StorageGB == nil {
		missing = append(missing, "storageGB")
	} else {
		p.storageGB = *in.StorageGB
	}
	if in.NetworkRef == nil || in.NetworkRef.ID == nil {
		missing = append(missing, "networkRef.id")
	} else {
		p.networkID = *in.NetworkRef.ID
	}
	if r := in.PasswordSecretRef; r == nil || r.Name == nil {
		missing = append(missing, "passwordSecretRef.name")
	} else {
		p.passwordSecretName = *r.Name
	}
	if r := in.PasswordSecretRef; r == nil || r.Key == nil {
		missing = append(missing, "passwordSecretRef.key")
	} else {
		p.passwordSecretKey = *r.Key
	}
	if len(missing) > 0 {
		return nil, errors.New(fmt.Sprintf("spec.parameters is missing required field(s): %s", strings.Join(missing, ", ")))
	}

	if in.Engine != nil {
		p.engine = string(*in.Engine)
	} else {
		p.engine = "None"
	}
	p.engineVersion = none(in.EngineVersion)
	if in.ProviderConfigName != nil && *in.ProviderConfigName != "" {
		p.providerConfigName = *in.ProviderConfigName
	}
	if in.ManagementPolicies != nil {
		for _, m := range *in.ManagementPolicies {
			p.managementPolicies = append(p.managementPolicies, string(m))
		}
	}
	if len(p.managementPolicies) == 0 {
		p.managementPolicies = []string{"*"}
	}
	return p, nil
}
