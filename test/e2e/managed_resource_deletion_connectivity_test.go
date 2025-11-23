/*
Copyright 2025 The Crossplane Authors.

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

package e2e

import (
	"context"
	"testing"

	"sigs.k8s.io/e2e-framework/pkg/envconf"
	"sigs.k8s.io/e2e-framework/pkg/features"

	"github.com/crossplane/crossplane/v2/test/e2e/config"
)

// TestManagedResourceDeletionWithConnectivityLoss tests that managed resources
// are not deleted from Kubernetes when connectivity to the provider is lost,
// ensuring external resources are not orphaned.
func TestManagedResourceDeletionWithConnectivityLoss(t *testing.T) {
	// NOTE: This test demonstrates the expected behavior after the fix is implemented.
	// The actual test would require setting up a provider and simulating connectivity loss.
	// For now, this is a placeholder test that documents the expected behavior.

	// The test should verify:
	// 1. Managed resource remains in Kubernetes during connectivity loss
	// 2. Finalizer is preserved, preventing premature deletion
	// 3. External resource deletion is retried after connectivity restored
	// 4. Final deletion occurs only after successful external cleanup

	feature := features.New("Managed Resource Deletion with Connectivity Loss").
		WithLabel(LabelArea, "managed-resources").
		WithLabel(LabelSize, LabelSizeLarge).
		WithLabel(config.LabelTestSuite, config.TestSuiteDefault).
		Assess("should not orphan external resources", func(ctx context.Context, t *testing.T, cfg *envconf.Config) context.Context {
			// TODO: Implement the actual test logic once the fix is in place
			// This would involve:
			// - Installing a test provider (e.g., provider-nop)
			// - Creating a managed resource
			// - Simulating connectivity loss (scaling provider to 0 replicas)
			// - Attempting deletion
			// - Verifying resource remains with finalizer
			// - Restoring connectivity
			// - Verifying final cleanup

			t.Skip("Test implementation pending - requires provider setup and connectivity simulation")

			return ctx
		}).Feature()

	// Run the test
	environment.Test(t, feature)
}
