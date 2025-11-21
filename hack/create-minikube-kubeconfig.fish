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

# This script creates a minimal kubeconfig file containing only the minikube context.

set -l CONTEXT "minikube"
set -l SCRIPT_DIR (dirname (status --current-filename))
set -l OUTPUT_FILE "$SCRIPT_DIR/minikube.kubeconfig.yaml"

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

log_info "Creating minimal kubeconfig for minikube context..."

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

# Remove existing file if present
if test -f "$OUTPUT_FILE"
    log_warn "File '$OUTPUT_FILE' already exists, recreating..."
end

# Create minimal kubeconfig using kubectl config view --minify --flatten
log_info "Extracting minimal kubeconfig for context '$CONTEXT'..."
if not oc --context=$CONTEXT config view --minify --flatten > "$OUTPUT_FILE"
    log_error "Failed to create kubeconfig file"
    test -f "$OUTPUT_FILE"; and rm "$OUTPUT_FILE"
    exit 1
end
log_success "Kubeconfig file created successfully"

# Verify the created kubeconfig
log_info "Verifying created kubeconfig..."
if not env KUBECONFIG="$OUTPUT_FILE" oc cluster-info &> /dev/null
    log_error "Created kubeconfig is not valid"
    rm "$OUTPUT_FILE"
    exit 1
end
log_success "Kubeconfig verification successful"

# Get cluster and user names for the summary
set -l CLUSTER_NAME (env KUBECONFIG="$OUTPUT_FILE" oc config view -o jsonpath='{.clusters[0].name}')
set -l USER_NAME (env KUBECONFIG="$OUTPUT_FILE" oc config view -o jsonpath='{.users[0].name}')

# Final summary
echo ""
log_success "=========================================="
log_success "Kubeconfig created successfully!"
log_success "=========================================="
log_info "Location: $OUTPUT_FILE"
log_info "Context: $CONTEXT (set as default)"
log_info "Cluster: $CLUSTER_NAME"
log_info "User: $USER_NAME"
log_info ""
log_info "To use this kubeconfig:"
log_info "  export KUBECONFIG=$OUTPUT_FILE"
log_info "  oc cluster-info"
echo ""

exit 0
