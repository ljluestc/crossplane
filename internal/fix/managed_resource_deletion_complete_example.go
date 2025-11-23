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

// Package fix contains a complete demonstration of the fix for issue #6878:
// "Managed resource is deleted from Crossplane but external provider resource remains when provider connectivity is lost"
//
// THIS IS A DEMONSTRATION ONLY. The actual fix must be implemented in the
// crossplane-runtime repository in pkg/reconciler/managed/reconciler.go
package fix

import (
	"context"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
)

// ExternalClient defines the interface for interacting with external provider APIs
type ExternalClient interface {
	Delete(ctx context.Context, mg resource.Managed) error
}

// Finalizer manages the Crossplane finalizer
type Finalizer interface {
	RemoveFinalizer(ctx context.Context, mg resource.Managed) error
}

// ManagedReconciler demonstrates the managed resource reconciliation logic
type ManagedReconciler struct {
	external ExternalClient
	finalizer Finalizer
	log       logging.Logger
}

// =====================================================================================
// CURRENT (BUGGY) IMPLEMENTATION
// =====================================================================================

// DeleteCurrentBuggy shows the current implementation that causes the bug
// where managed resources are deleted while external resources remain orphaned
func (r *ManagedReconciler) DeleteCurrentBuggy(ctx context.Context, mg resource.Managed) error {
	log := r.log.WithValues("name", mg.GetName(), "namespace", mg.GetNamespace())

	if !meta.WasDeleted(mg) {
		return nil // Not being deleted
	}

	log.Info("Deleting managed resource")

	// BUG: Remove finalizer first, regardless of external deletion success/failure
	if err := r.finalizer.RemoveFinalizer(ctx, mg); err != nil {
		log.Info("Failed to remove finalizer", "error", err)
		return errors.Wrap(err, "failed to remove finalizer")
	}

	// Try to delete external resource AFTER finalizer is already removed
	deleteCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	if err := r.external.Delete(deleteCtx, mg); err != nil {
		log.Info("Failed to delete external resource, but finalizer already removed",
			"error", err,
			"WARNING", "External resource may be orphaned!")

		// BUG: Even though external deletion failed, the finalizer is already gone
		// Kubernetes will garbage collect the managed resource, but the external
		// resource remains in the provider environment
		return errors.Wrap(err, "failed to delete external resource")
	}

	log.Info("Successfully deleted external resource")
	return nil
}

// =====================================================================================
// FIXED IMPLEMENTATION
// =====================================================================================

// DeleteFixed shows the corrected implementation that prevents orphaning
func (r *ManagedReconciler) DeleteFixed(ctx context.Context, mg resource.Managed) error {
	log := r.log.WithValues("name", mg.GetName(), "namespace", mg.GetNamespace())

	if !meta.WasDeleted(mg) {
		return nil // Not being deleted
	}

	log.Info("Deleting managed resource")

	// NOTE: In the actual implementation, you would check deletion policy here:
	// if mg.GetDeletionPolicy() == resource.DeletionOrphan {
	//     return r.finalizer.RemoveFinalizer(ctx, mg)
	// }

	// For DeletionDelete (default behavior), delete external resource FIRST
	deleteCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	// CRITICAL: Attempt external deletion BEFORE removing finalizer
	if err := r.external.Delete(deleteCtx, mg); err != nil {
		log.Info("Failed to delete external resource, preserving finalizer",
			"error", err,
			"requeue-after", 30*time.Second)

		// FIX: Do NOT remove the finalizer if external deletion fails
		// This ensures the managed resource remains in Kubernetes until
		// the external resource can be successfully deleted
		return errors.Wrap(err, "failed to delete external resource")
	}

	log.Info("Successfully deleted external resource")

	// Only remove the finalizer AFTER successful external deletion
	if err := r.finalizer.RemoveFinalizer(ctx, mg); err != nil {
		log.Info("Failed to remove finalizer", "error", err)
		return errors.Wrap(err, "failed to remove finalizer")
	}

	log.Info("Successfully removed finalizer")
	return nil
}

// =====================================================================================
// EXPLANATION OF THE FIX
// =====================================================================================

/*
The key differences between the buggy and fixed implementations:

1. **Order of Operations**:
   - Buggy: Remove finalizer → Try external deletion
   - Fixed: Try external deletion → Remove finalizer only on success

2. **Error Handling**:
   - Buggy: Finalizer removed regardless of external deletion outcome
   - Fixed: Finalizer preserved if external deletion fails

3. **Resource Lifecycle**:
   - Buggy: Managed resource disappears from Kubernetes even if external resource persists
   - Fixed: Managed resource remains visible in Kubernetes until external cleanup is confirmed

4. **Reconciliation Behavior**:
   - Buggy: Failed external deletion is logged but finalizer is gone, preventing retries
   - Fixed: Failed external deletion returns error, triggering requeue with finalizer intact

This fix ensures that:
- External resources are never orphaned due to connectivity issues
- Managed resources remain visible in Kubernetes until cleanup is confirmed
- The system is resilient to temporary connectivity failures
- The deletion process is reliable even with connectivity problems

The actual implementation should be in crossplane-runtime/pkg/reconciler/managed/reconciler.go
in the Reconciler's Delete method. The deletion policy check (DeletionOrphan vs DeletionDelete)
would also need to be implemented based on the actual resource interface available.
*/
