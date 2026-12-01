// Package e2e holds the end-to-end test of the BillSplit image. The test has
// the build tag e2e: it starts the image with testcontainers, bootstraps an
// empty bucket and runs the scenario from internal/e2e against it.
// Run it with `make e2e` from the billsplit directory.
package e2e
