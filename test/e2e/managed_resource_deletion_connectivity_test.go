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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/crossplane/crossplane/test/e2e/funcs"
)

// TestManagedResourceDeletionWithConnectivityLoss tests that managed resources
// are not deleted from Kubernetes when connectivity to the provider is lost,
// ensuring external resources are not orphaned.
func TestManagedResourceDeletionWithConnectivityLoss() {
	// This test requires a provider that supports managed resources.
	// We'll use the nop provider for this test as it's designed for testing.

	BeforeEach(OncePerOrdered, func() {
		CheckTestEnvironment()
	})

	Context("Managed Resource Deletion with Connectivity Loss", Ordered, func() {
		It("Should not delete managed resource from Kubernetes when external deletion fails", func(ctx context.Context) {
			By("Creating a managed resource")
			// Create a NopResource managed resource
			mr := &funcs.ManagedResource{
				Name:      "test-nop-resource",
				Namespace: "default",
				Spec: map[string]interface{}{
					"deletionPolicy": "Delete", // Ensure deletion policy is set to Delete
				},
			}

			// Apply the managed resource
			funcs.ApplyResources(ctx, GinkgoT(), GetScheme(), mr)

			By("Verifying the managed resource exists")
			// Verify the managed resource was created
			key := types.NamespacedName{Name: mr.Name, Namespace: mr.Namespace}
			Eventually(func() error {
				return GetResource(ctx, key, mr)
			}, 30*time.Second, 5*time.Second).Should(Succeed())

			By("Simulating connectivity loss")
			// This would typically involve:
			// 1. Blocking network access to the provider API
			// 2. Or stopping the provider controller
			// For this test, we'll simulate by directly manipulating the provider deployment

			// Scale down the provider deployment to simulate connectivity loss
			providerDeployment := &funcs.Deployment{
				Name:      "provider-nop", // Adjust based on actual provider name
				Namespace: "crossplane-system",
			}

			// Scale to 0 replicas to simulate provider being unavailable
			funcs.ScaleDeployment(ctx, GinkgoT(), providerDeployment, 0)

			By("Attempting to delete the managed resource while connectivity is lost")
			// Delete the managed resource
			funcs.DeleteResources(ctx, GinkgoT(), "testdata/managed-resource.yaml")

			By("Verifying managed resource is NOT deleted from Kubernetes")
			// The managed resource should still exist because:
			// 1. It has a finalizer
			// 2. The finalizer removal should fail due to connectivity issues
			// 3. Therefore the resource should remain in Kubernetes

			Consistently(func() error {
				return GetResource(ctx, key, mr)
			}, 2*time.Minute, 10*time.Second).Should(Succeed())

			By("Verifying the managed resource has deletion timestamp and finalizer")
			// Check that deletion timestamp is set
			Expect(mr.GetDeletionTimestamp()).ShouldNot(BeNil())

			// Check that finalizer is still present
			Expect(mr.GetFinalizers()).Should(ContainElement("finalizer.managedresource.crossplane.io"))

			By("Restoring connectivity")
			// Scale the provider deployment back up
			funcs.ScaleDeployment(ctx, GinkgoT(), providerDeployment, 1)

			By("Verifying managed resource is eventually deleted after connectivity is restored")
			// Now that connectivity is restored, the managed resource should be properly deleted
			Eventually(func() bool {
				err := GetResource(ctx, key, mr)
				return err != nil // Resource should no longer exist
			}, 5*time.Minute, 30*time.Second).Should(BeTrue())
		})
	})
}
