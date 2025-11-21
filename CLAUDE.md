# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Boskos (βοσκός - "shepherd" in Greek) is a resource manager service that handles different kinds of resources and transitions between states. It's part of the Kubernetes SIG Testing infrastructure.

**Core Concept**: Boskos manages resource lifecycles through state transitions (free → busy → dirty → cleaning → free) and supports both static resources (physically created) and dynamic resources (automatically created/destroyed based on demand).

## Build and Development Commands

### Building
```bash
# Build all packages
make build

# Build specific command (outputs to _output/bin/)
make boskos
make reaper
make janitor
make cleaner
make boskosctl

# Build all commands
make $(find ./cmd/ -maxdepth 1 -type d | xargs -n1 basename | grep -v cmd)
```

### Testing
```bash
# Run all tests
make test

# Run tests for specific package
make test WHAT=./handlers
make test WHAT=./ranch
```

### Linting and Verification
```bash
# Run all verification (boilerplate, lint, modules, codegen)
make verify

# Individual checks
make verify-lint          # golangci-lint with timeout 3m0s
make verify-boilerplate   # License header checks
make verify-modules       # Go module consistency
make verify-codegen       # Controller-gen for CRDs

# Just run linter
make verify-lint
```

### Code Generation
```bash
# Generate CRD code (controller-gen)
make codegen
```

### Containers
```bash
# Build Docker images for all commands
make images

# Build specific image
make boskos-image
make reaper-image
```

### Local Testing

**In-memory mode** (for quick testing without k8s):
```bash
# Start boskos with fake config
go run cmd/boskos/boskos.go -in_memory -config=hack/local-resources.yaml

# Test with curl
curl 'http://127.0.0.1:8080/acquire?type=project&state=free&dest=busy&owner=user'
```

**Kubernetes deployment**:
```bash
# Deploy to cluster using kustomize
kustomize build deployments/overlays/example | kubectl apply -f-

# Or use make targets (legacy)
make server-deployment
make service
```

## Architecture

### Component Hierarchy

```
boskos (main server)
├── ranch/           - Core resource management logic
│   ├── Storage interface to crds/ or storage/
│   └── Request priority queue
├── handlers/        - HTTP API handlers
├── crds/           - Kubernetes CRD client (production storage)
└── storage/        - In-memory storage implementation (testing)

Supporting Components:
├── reaper/         - Resets stale resources (not updated recently)
├── janitor/        - Cleans dirty resources (sub-janitor processes)
├── cleaner/        - Marks ToBeDeleted → Tombstone for safe deletion
├── mason/          - Creates virtual from physical resources
└── metrics/        - Prometheus metrics endpoint
```

### Key Abstractions

**Ranch**: The core resource manager (ranch/ranch.go)
- Manages resource acquisition, release, updates
- Handles priority queuing for requests
- Coordinates with storage layer (either CRDs or in-memory)

**Storage Layer** (storage.PersistenceLayer interface):
- `crds/`: Production implementation using Kubernetes Custom Resources
- `storage/`: In-memory implementation for testing and local dev

**Resource States**: Free → Busy → Dirty → Cleaning → Free
- Special states: Leased (for mason), ToBeDeleted, Tombstone

**Dynamic Resources**: Auto-created when demand exceeds min-count, deleted when expired or above max-count
- Defined in config with `needs:` specifying dependencies
- Example: aws-cluster needs aws-account

### API Surface

All HTTP endpoints are in `handlers/handlers.go`:
- `POST /acquire` - Get resource by type+state
- `POST /acquirebystate` - Get multiple resources by state
- `POST /release` - Release resource to target state
- `POST /update` - Heartbeat to maintain lease
- `POST /reset` - Reset expired resources
- `GET /metric` - Prometheus metrics

### Configuration

Resources defined in YAML (see `hack/local-resources.yaml` or `deployments/overlays/example/boskos-resources.yaml`):

```yaml
resources:
  - type: "resource-type"
    state: free
    names: ["res1", "res2"]    # Static resources
  - type: "dynamic-type"
    state: dirty
    min-count: 1               # Dynamic resources
    max-count: 5
    lifespan: 48h
    needs:
      resource-type: 1
    config:
      type: ResourceTypeImpl
      content: "..."
```

Config updates: Edit YAML → PR → merge → `make update-config` → Boskos auto-reloads every 10min

## Important Patterns

### Storage Interface
All storage operations go through `storage.PersistenceLayer`:
- Add, Delete, Update, Get, List
- Two implementations: in-memory (testing) and CRD (production)
- Ranch component doesn't know which backend it uses

### Resource Lifecycle
1. **Acquire**: Client requests resource (type, current state, dest state, owner)
2. **Update**: Client sends periodic heartbeats to maintain lease
3. **Release**: Client returns resource to new state (usually "dirty")
4. **Reaper**: Detects stale leases, resets to dirty
5. **Janitor**: Cleans dirty resources, returns to free

### Mason Pattern
For virtual resources that need physical resources:
1. Acquire physical resources (e.g., GCP project)
2. Create virtual resource (e.g., GKE cluster)
3. Store metadata in UserData
4. Physical resources go to "leased" state
5. On deletion: Release physical resources as dirty

### Testing Approach
- Use in-memory storage for unit tests
- See handlers/handlers_test.go for HTTP handler testing patterns
- Ranch tests use mock storage

## Common Development Tasks

### Adding a New Resource Type
1. Add to config YAML with type, state, names (or min/max-count for dynamic)
2. For dynamic: Define `needs:` and optionally `config:` section
3. If needs custom cleanup: Implement janitor for that type
4. Update config: `make update-config` (for k8s deployments)

### Adding a New API Endpoint
1. Define handler function in `handlers/handlers.go`
2. Register route in main boskos server setup
3. Add tests in `handlers/handlers_test.go`
4. Update API docs in README.md

### Debugging Resource Leaks
1. Check `/metric` endpoint for resource ownership
2. Look at reaper logs for resources being reset
3. Verify clients are sending heartbeats via `/update`
4. Check resource UserData for LEASED_RESOURCES if using mason

## Go Version

Required: Go 1.23.4 (enforced by `hack/ensure-go.sh`)

## Dependencies

Key external dependencies:
- Kubernetes client-go v0.28.3
- controller-runtime v0.16.5 (for CRD management)
- Prow libraries (sigs.k8s.io/prow)
- AWS SDK v2, IBM Cloud SDK (for cloud janitors)

## Tools

Managed in `hack/tools/` with pinned versions:
- gotestsum v1.12.2
- golangci-lint v1.64.8
- controller-gen v0.17.3

Install via make targets (auto-installed when needed):
```bash
make verify-lint  # installs golangci-lint
make test         # installs gotestsum
make codegen      # installs controller-gen
```
