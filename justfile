set shell := ["bash", "-euo", "pipefail", "-c"]

export CGO_ENABLED := "0"

default:
  @just --list

init:
  pre-commit install --install-hooks

fmt:
  gofmt -w cmd internal
  nix fmt -- flake.nix

check:
  pre-commit run --all-files
  test -z "$(gofmt -l cmd internal)"
  go test ./...
  CGO_ENABLED=1 go test -race ./...
  go vet ./...
  nix flake check .
  nix flake check --no-build --all-systems .

ci: check

update:
  nix flake update
