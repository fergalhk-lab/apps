package main

//go:generate go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.20.1 object paths=./api/... crd:crdVersions=v1 rbac:roleName=capi-bootstrapper paths=./... output:crd:dir=./config/crd output:rbac:dir=./config/rbac
