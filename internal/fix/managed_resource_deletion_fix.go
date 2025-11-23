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

// Package fix contains proposed fixes for Crossplane issues.
// This file demonstrates the fix for issue #6878: managed resources
// being deleted from Crossplane when provider connectivity is lost.
//
// THE ACTUAL FIX MUST BE IMPLEMENTED IN THE crossplane-runtime REPOSITORY
// in the pkg/reconciler/managed package.
package fix

import (
	"context"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
)

// ManagedReconcilerDeleteFix demonstrates the correct deletion logic
// for managed resources to prevent orphaning external resources when
// connectivity is lost.
//
// This is a demonstration of what should be implemented in crossplane-runtime.
type ManagedReconcilerDeleteFix struct {
	// ExternalClient is the client used to interact with external provider APIs
	ExternalClient interface {
		Delete(ctx context.Context, mg resource.Managed) error
	}

	// Finalizer manages the Crossplane finalizer
	Finalizer resource.Finalizer

	log logging.Logger
}

// Delete handles the deletion of a managed resource with proper error handling
// to prevent orphaning external resources when connectivity fails.
//
// NOTE: This is a conceptual demonstration. In practice, the deletion policy
// check would be done using the appropriate interface methods from crossplane-runtime.
func (r *ManagedReconcilerDeleteFix) Delete(ctx context.Context, mg resource.Managed) error {
	log := r.log.WithValues("name", mg.GetName(), "namespace", mg.GetNamespace())

	if !meta.WasDeleted(mg) {
		return nil // Not being deleted
	}

	log.Info("Deleting managed resource")

	// TODO: Check deletion policy - in real implementation, this would use:
	// if mg.GetDeletionPolicy() == resource.DeletionOrphan {
	//     return r.Finalizer.RemoveFinalizer(ctx, mg)
	// }

	// For DeletionPolicy == Delete (default), we need to delete the external resource
	// BEFORE removing the finalizer

	// Set a reasonable timeout for external deletion
	deleteCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	// Attempt to delete the external resource
	if err := r.ExternalClient.Delete(deleteCtx, mg); err != nil {
		log.Info("Failed to delete external resource, will retry",
			"error", err,
			"requeue-after", 30*time.Second)

		// CRITICAL: Do NOT remove the finalizer if external deletion fails
		// This ensures the managed resource remains in Kubernetes until
		// the external resource can be successfully deleted

		// Return an error to trigger requeue, but don't remove finalizer
		return errors.Wrap(err, "failed to delete external resource")
	}

	log.Info("Successfully deleted external resource")

	// Only remove the finalizer AFTER successful external deletion
	if err := r.Finalizer.RemoveFinalizer(ctx, mg); err != nil {
		log.Info("Failed to remove finalizer", "error", err)
		return errors.Wrap(err, "failed to remove finalizer")
	}

	log.Info("Successfully removed finalizer")
	return nil
}

// Key points of this fix:
//
// 1. When a managed resource is marked for deletion (deletionTimestamp set):
//    - If deletionPolicy is "Orphan": immediately remove finalizer
//    - If deletionPolicy is "Delete": attempt to delete external resource first
//
// 2. External deletion is attempted with a timeout
//
// 3. If external deletion fails (due to connectivity issues, etc.):
//    - DO NOT remove the finalizer
//    - Return an error to trigger requeue
//    - The managed resource remains in Kubernetes with deletionTimestamp
//
// 4. Only when external deletion succeeds:
//    - Remove the finalizer
//    - Allow Kubernetes garbage collection to remove the managed resource
//
// This ensures that:
// - External resources are never orphaned due to connectivity issues
// - Managed resources remain visible in Kubernetes until external cleanup is confirmed
// - The system is resilient to temporary connectivity failures
