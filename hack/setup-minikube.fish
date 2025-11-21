#!/usr/bin/env fish
# Copyright 2025 The Kubernetes Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# This script sets up a minikube cluster for local boskos development.

set -l NAMESPACE "boskos"
set -l CONTEXT "minikube"
set -l CRD_FILE "deployments/base/crd.yaml"

# Color output helpers using fish's set_color
function log_info
    echo (set_color green)"[INFO]    "(set_color normal) (string join ' ' $argv)
end

function log_error
    echo (set_color red)"[ERROR]   "(set_color normal) (string join ' ' $argv)
end

function log_warn
    echo (set_color yellow)"[WARN]    "(set_color normal) (string join ' ' $argv)
end

function log_success
    echo (set_color green)"[SUCCESS] "(set_color normal) (string join ' ' $argv)
end

# Get the script directory and project root
set -l SCRIPT_DIR (dirname (status --current-filename))
set -l PROJECT_ROOT (cd $SCRIPT_DIR/..; and pwd)

log_info "Starting minikube setup for boskos development..."
log_info "Project root: $PROJECT_ROOT"

# Check if oc is available
log_info "Verifying oc command availability..."
if not command -v oc &> /dev/null
    log_error "oc command not found. Please install OpenShift CLI (oc)."
    exit 1
end
log_success "oc command is available"

# Test connectivity to minikube cluster
log_info "Testing connection to minikube cluster with context '$CONTEXT'..."
if not oc --context=$CONTEXT cluster-info &> /dev/null
    log_error "Cannot connect to minikube cluster using context '$CONTEXT'."
    log_error "Please ensure minikube is running and the context is configured."
    log_error "You can start minikube with: minikube start"
    exit 1
end
log_success "Successfully connected to minikube cluster"

# Display cluster info
log_info "Cluster information:"
oc --context=$CONTEXT cluster-info

# Create namespace
log_info "Creating namespace '$NAMESPACE'..."
if oc --context=$CONTEXT get namespace $NAMESPACE &> /dev/null
    log_warn "Namespace '$NAMESPACE' already exists, skipping creation"
else
    if oc --context=$CONTEXT create namespace $NAMESPACE
        log_success "Namespace '$NAMESPACE' created successfully"
    else
        log_error "Failed to create namespace '$NAMESPACE'"
        exit 1
    end
end

# Install CRDs
log_info "Installing Boskos CRDs from $CRD_FILE..."
if not test -f "$PROJECT_ROOT/$CRD_FILE"
    log_error "CRD file not found at $PROJECT_ROOT/$CRD_FILE"
    exit 1
end

if oc --context=$CONTEXT apply -f "$PROJECT_ROOT/$CRD_FILE"
    log_success "CRDs installed successfully"
else
    log_error "Failed to install CRDs"
    exit 1
end

# Verify CRDs are installed
log_info "Verifying CRD installation..."
set -l crds_ok 1
for crd in "dynamicresourcelifecycles.boskos.k8s.io" "resources.boskos.k8s.io"
    if oc --context=$CONTEXT get crd $crd &> /dev/null
        log_success "CRD '$crd' is installed"
    else
        log_error "CRD '$crd' not found"
        set crds_ok 0
    end
end

if test $crds_ok -eq 0
    log_error "CRD verification failed"
    exit 1
end

# Final summary
echo ""
log_success "=========================================="
log_success "Minikube setup completed successfully!"
log_success "=========================================="
log_info "Namespace: $NAMESPACE"
log_info "Context: $CONTEXT"
log_info ""
log_info "Next steps:"
log_info "  - Deploy boskos components to the '$NAMESPACE' namespace"
log_info "  - Create resource configurations"
log_info "  - Use 'oc --context=$CONTEXT -n $NAMESPACE' to interact with the cluster"
echo ""

exit 0
