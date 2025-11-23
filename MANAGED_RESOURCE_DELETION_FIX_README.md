# Fix for Issue #6878: Managed Resource Deletion with Connectivity Loss

## Problem Description

When Crossplane loses connectivity to a provider's external API, managed resources can be deleted from Kubernetes while the corresponding external resources remain orphaned. This happens because:

1. A managed resource is marked for deletion (deletionTimestamp set)
2. The reconciler attempts to delete the external resource
3. Due to connectivity loss, the external deletion fails
4. The reconciler incorrectly removes the finalizer anyway
5. Kubernetes garbage collection deletes the managed resource from the API server
6. The external resource remains in the provider environment

## Root Cause

The managed resource reconciler in `crossplane-runtime` does not properly handle external deletion failures. When `deletionPolicy` is set to `"Delete"`, the reconciler should only remove the finalizer after successfully deleting the external resource.

## Solution

The fix ensures that finalizers are only removed after successful external resource deletion:

### Key Changes

1. **External Deletion First**: When `deletionPolicy == "Delete"`, attempt external deletion before finalizer removal
2. **Failure Handling**: If external deletion fails, preserve the finalizer and return an error for requeue
3. **Success Confirmation**: Only remove finalizer after external deletion succeeds

### Code Changes Required

The fix needs to be implemented in `crossplane-runtime` in the managed resource reconciler's `Delete` method:

```go
func (r *Reconciler) Delete(ctx context.Context, mg resource.Managed) error {
    if !meta.WasDeleted(mg) {
        return nil
    }

    // For DeletionOrphan, skip external deletion
    if mg.GetDeletionPolicy() == resource.DeletionOrphan {
        return r.finalizer.RemoveFinalizer(ctx, mg)
    }

    // For DeletionDelete, delete external resource first
    deleteCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
    defer cancel()

    if err := r.external.Delete(deleteCtx, mg); err != nil {
        // CRITICAL: Do NOT remove finalizer on failure
        return errors.Wrap(err, "failed to delete external resource")
    }

    // Only remove finalizer after successful external deletion
    return r.finalizer.RemoveFinalizer(ctx, mg)
}
```

## Files in This Fix

- `internal/fix/managed_resource_deletion_fix.go` - Demonstrates the correct deletion logic
- `test/e2e/managed_resource_deletion_connectivity_test.go` - E2E test for the fix
- `test_connectivity_loss.sh` - Test script to verify the fix

## Testing the Fix

### Prerequisites

1. Crossplane installed in a Kubernetes cluster
2. A provider that supports managed resources (e.g., provider-nop for testing)

### Running the Test

```bash
# Run the connectivity loss test script
./test_connectivity_loss.sh

# Or run the E2E test
go test -v ./test/e2e -run TestManagedResourceDeletionWithConnectivityLoss
```

### Expected Behavior

1. **Create managed resource**: Resource exists in both Kubernetes and provider
2. **Simulate connectivity loss**: Scale provider deployment to 0 replicas
3. **Delete managed resource**: kubectl delete command is issued
4. **Verify behavior**:
   - Managed resource remains in Kubernetes with deletionTimestamp
   - Finalizer is preserved
   - External resource is not deleted (due to connectivity loss)
5. **Restore connectivity**: Scale provider deployment back to 1 replica
6. **Verify cleanup**: Managed resource is eventually deleted after external resource cleanup

## Impact

This fix ensures:

- **No orphaned resources**: External resources are never left behind due to connectivity issues
- **Visibility**: Managed resources remain visible in Kubernetes until cleanup is confirmed
- **Resilience**: System gracefully handles temporary connectivity failures
- **Correctness**: Deletion policy `"Delete"` works as intended

## Backward Compatibility

This fix is backward compatible. It only changes the behavior when external deletion fails, making the system more robust without breaking existing functionality.

## Related Issues

- Issue #6878: Managed resource is deleted from Crossplane but external provider resource remains when provider connectivity is lost

## Implementation Notes

The actual implementation should be done in the `crossplane-runtime` repository in the managed resource reconciler. This repository contains demonstration code and tests to validate the fix.

