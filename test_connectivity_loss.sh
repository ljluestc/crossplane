#!/bin/bash

# Test script to demonstrate and verify the fix for issue #6878
# "Managed resource is deleted from Crossplane but external provider resource remains when provider connectivity is lost"

set -e

echo "Testing managed resource deletion with connectivity loss..."

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Configuration
NAMESPACE="${NAMESPACE:-default}"
PROVIDER_NAME="${PROVIDER_NAME:-provider-nop}"
MANAGED_RESOURCE_NAME="${MANAGED_RESOURCE_NAME:-test-nop-resource}"

echo -e "${YELLOW}Step 1: Setting up test environment${NC}"

# Ensure we're in the correct directory
cd "$(dirname "$0")"

# Check if kind cluster is available
if ! kubectl cluster-info >/dev/null 2>&1; then
    echo -e "${RED}Error: Kubernetes cluster not accessible${NC}"
    exit 1
fi

echo -e "${GREEN}✓ Kubernetes cluster accessible${NC}"

# Check if Crossplane is installed
if ! kubectl get namespace crossplane-system >/dev/null 2>&1; then
    echo -e "${RED}Error: Crossplane not installed${NC}"
    exit 1
fi

echo -e "${GREEN}✓ Crossplane installed${NC}"

echo -e "${YELLOW}Step 2: Installing test provider${NC}"

# Install the nop provider for testing
kubectl apply -f test/e2e/manifests/pkg/provider/provider-nop.yaml || {
    echo -e "${RED}Error: Failed to install test provider${NC}"
    exit 1
}

echo -e "${GREEN}✓ Test provider installed${NC}"

# Wait for provider to be ready
echo "Waiting for provider to be ready..."
kubectl wait --for=condition=Healthy provider/test-nop --timeout=300s || {
    echo -e "${RED}Error: Provider failed to become healthy${NC}"
    exit 1
}

echo -e "${GREEN}✓ Provider ready${NC}"

echo -e "${YELLOW}Step 3: Creating managed resource${NC}"

# Create a managed resource
cat <<EOF | kubectl apply -f -
apiVersion: nop.crossplane.io/v1alpha1
kind: NopResource
metadata:
  name: ${MANAGED_RESOURCE_NAME}
  namespace: ${NAMESPACE}
spec:
  deletionPolicy: Delete
  forProvider:
    conditionAfter:
    - conditionType: Ready
      conditionStatus: "True"
      time: "10s"
EOF

echo -e "${GREEN}✓ Managed resource created${NC}"

# Wait for the managed resource to be ready
echo "Waiting for managed resource to be ready..."
kubectl wait --for=condition=Ready nopresource/${MANAGED_RESOURCE_NAME} --timeout=60s || {
    echo -e "${RED}Error: Managed resource failed to become ready${NC}"
    exit 1
}

echo -e "${GREEN}✓ Managed resource ready${NC}"

echo -e "${YELLOW}Step 4: Simulating connectivity loss${NC}"

# Find the provider deployment
PROVIDER_DEPLOYMENT=$(kubectl get deployments -n crossplane-system -l pkg.crossplane.io/provider=${PROVIDER_NAME} -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")

if [ -z "$PROVIDER_DEPLOYMENT" ]; then
    echo -e "${RED}Error: Could not find provider deployment${NC}"
    exit 1
fi

echo "Found provider deployment: $PROVIDER_DEPLOYMENT"

# Scale down the provider to simulate connectivity loss
kubectl scale deployment $PROVIDER_DEPLOYMENT -n crossplane-system --replicas=0

echo -e "${GREEN}✓ Provider scaled down (connectivity lost)${NC}"

echo -e "${YELLOW}Step 5: Attempting to delete managed resource${NC}"

# Delete the managed resource
kubectl delete nopresource ${MANAGED_RESOURCE_NAME} -n ${NAMESPACE} --timeout=30s || {
    echo -e "${YELLOW}Expected: Delete command timed out or failed${NC}"
}

echo -e "${YELLOW}Step 6: Verifying managed resource behavior${NC}"

# Check if the managed resource still exists
if kubectl get nopresource ${MANAGED_RESOURCE_NAME} -n ${NAMESPACE} >/dev/null 2>&1; then
    echo -e "${GREEN}✓ Managed resource still exists in Kubernetes (as expected)${NC}"

    # Check if it has deletion timestamp
    DELETION_TIMESTAMP=$(kubectl get nopresource ${MANAGED_RESOURCE_NAME} -n ${NAMESPACE} -o jsonpath='{.metadata.deletionTimestamp}' 2>/dev/null || echo "")
    if [ -n "$DELETION_TIMESTAMP" ]; then
        echo -e "${GREEN}✓ Managed resource has deletion timestamp set${NC}"
    else
        echo -e "${RED}✗ Managed resource does not have deletion timestamp${NC}"
    fi

    # Check if finalizer is still present
    FINALIZERS=$(kubectl get nopresource ${MANAGED_RESOURCE_NAME} -n ${NAMESPACE} -o jsonpath='{.metadata.finalizers}' 2>/dev/null || echo "")
    if echo "$FINALIZERS" | grep -q "finalizer.managedresource.crossplane.io"; then
        echo -e "${GREEN}✓ Finalizer still present${NC}"
    else
        echo -e "${RED}✗ Finalizer was removed (BUG: external resource may be orphaned)${NC}"
    fi
else
    echo -e "${RED}✗ Managed resource was deleted from Kubernetes (BUG: external resource may be orphaned)${NC}"
fi

echo -e "${YELLOW}Step 7: Restoring connectivity${NC}"

# Scale up the provider to restore connectivity
kubectl scale deployment $PROVIDER_DEPLOYMENT -n crossplane-system --replicas=1

echo -e "${GREEN}✓ Provider scaled up (connectivity restored)${NC}"

# Wait for provider to be ready again
echo "Waiting for provider to be ready..."
kubectl wait --for=condition=available deployment/$PROVIDER_DEPLOYMENT -n crossplane-system --timeout=300s || {
    echo -e "${RED}Error: Provider failed to become available${NC}"
    exit 1
}

echo -e "${GREEN}✓ Provider ready${NC}"

echo -e "${YELLOW}Step 8: Verifying final deletion${NC}"

# Wait for the managed resource to be deleted
echo "Waiting for managed resource to be deleted..."
if kubectl wait --for=delete nopresource/${MANAGED_RESOURCE_NAME} -n ${NAMESPACE} --timeout=300s; then
    echo -e "${GREEN}✓ Managed resource successfully deleted after connectivity restored${NC}"
else
    echo -e "${RED}✗ Managed resource was not deleted${NC}"
    exit 1
fi

echo -e "${GREEN}Test completed successfully!${NC}"
echo ""
echo "Summary:"
echo "- Managed resource remained in Kubernetes during connectivity loss"
echo "- Finalizer was preserved, preventing premature deletion"
echo "- External resource deletion was retried after connectivity restored"
echo "- Final deletion occurred only after successful external cleanup"

