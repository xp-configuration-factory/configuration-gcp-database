package main

import (
	"context"
	"encoding/json"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"
	"github.com/crossplane/function-sdk-go/response"

	platformgcpv1alpha1 "dev.upbound.io/models/io/upbound/platform/gcp/v1alpha1"
)

// Function composes a Cloud SQL instance with private service networking, a
// database, a user and the connection secret.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction composes the resources of a SQLInstance XR. The database and
// the user wait for the instance to run, and stay once they exist.
func (f *Function) RunFunction(_ context.Context, req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {
	f.log.Info("Running function", "tag", req.GetMeta().GetTag())
	rsp := response.To(req, response.DefaultTTL)

	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get observed composite resource"))
		return rsp, nil
	}
	var xr platformgcpv1alpha1.SQLInstance
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot convert composite resource"))
		return rsp, nil
	}
	p, err := parseParameters(&xr)
	if err != nil {
		response.Fatal(rsp, err)
		return rsp, nil
	}

	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get observed composed resources"))
		return rsp, nil
	}
	desired, err := request.GetDesiredComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get desired composed resources"))
		return rsp, nil
	}

	// privateIpAddress is only populated once GCP reports the instance as
	// RUNNABLE, which is later than Crossplane's Ready=True condition.
	instance, instanceObserved := observed[keyDBInstance]
	var ip, caCert string
	if instanceObserved {
		ip, _ = instance.Resource.GetString("status.atProvider.privateIpAddress")
		caCert, _ = instance.Resource.GetString("status.atProvider.serverCaCert[0].cert")
	}
	instanceReady := ip != ""

	// Keep the dependents once they exist, so they are never deleted by accident.
	_, userObserved := observed[keyDatabaseUser]
	_, databaseObserved := observed[keyUpboundDatabase]

	models := map[resource.Name]any{
		keyPrivateIPAddress:  globalAddress(p),
		keyPrivateConnection: privateConnection(p),
		keyDBInstance:        dbInstance(p),
	}
	if instanceReady || userObserved {
		models[keyDatabaseUser] = databaseUser(p)
	}
	if instanceReady || databaseObserved {
		models[keyUpboundDatabase] = upboundDatabase(p)
	}

	// The password is already base64 in the user's connection details, which
	// is what a Secret's data holds, so it is copied as it is.
	var data map[string][]byte
	if user, ok := observed[keyDatabaseUser]; ok && instanceObserved {
		data = map[string][]byte{
			"host":                    []byte(ip),
			"serverCACertificateCert": []byte(caCert),
			"username":                []byte(databaseUserName),
			"password":                append([]byte{}, user.ConnectionDetails["password"]...),
		}
	}
	models[keyConnectionSecret] = connectionSecret(p, data)

	// A Database or User can't observe, and so can't finish deleting, once its
	// instance is gone: keep the instance until both are deleted.
	if instanceObserved {
		for _, by := range []resource.Name{keyDatabaseUser, keyUpboundDatabase} {
			if user, ok := observed[by]; ok {
				models[usageName(by)] = usage(instance.Resource, user.Resource, by)
			}
		}
	}

	for name, model := range models {
		c := composed.New()
		if err := convertViaJSON(c, model); err != nil {
			response.Fatal(rsp, errors.Wrapf(err, "cannot convert %s", name))
			return rsp, nil
		}
		desired[name] = &resource.DesiredComposed{Resource: c}
	}

	if err := response.SetDesiredComposedResources(rsp, desired); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot set desired composed resources"))
		return rsp, nil
	}
	return rsp, nil
}

// convertViaJSON converts between the generated models, which are not
// runtime.Objects, and the SDK's resource types.
func convertViaJSON(to, from any) error {
	bs, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(bs, to)
}
