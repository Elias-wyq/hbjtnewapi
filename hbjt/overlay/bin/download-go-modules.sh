#!/bin/sh
# Keep successful downloads in this build layer across bounded retries.
set -eu

attempt=1
while [ "$attempt" -le 3 ]; do
  echo "Go dependency download attempt $attempt/3"
  if go mod download; then
    exit 0
  fi
  if [ "$attempt" -eq 3 ]; then
    break
  fi
  delay=$((attempt * 5))
  echo "Download interrupted; retrying in ${delay}s using the existing module cache." >&2
  sleep "$delay"
  attempt=$((attempt + 1))
done

echo 'Batch downloads failed; switching to one module at a time using the existing cache.' >&2
modules=$(mktemp)
trap 'rm -f "$modules"' 0
# Respect remote replacements, skip local replacements and synthetic toolchain entries.
format='{{if and (not .Main) (ne .Path "go") (ne .Path "toolchain")}}{{if .Replace}}{{if .Replace.Version}}{{.Replace.Path}}@{{.Replace.Version}}{{end}}{{else}}{{.Path}}@{{.Version}}{{end}}{{end}}'
if ! go list -m -f "$format" all > "$modules"; then
  echo 'Could not resolve the module list; stopping the image build.' >&2
  exit 1
fi

while IFS= read -r module || [ -n "$module" ]; do
  [ -n "$module" ] || continue
  attempt=1
  while [ "$attempt" -le 3 ]; do
    echo "Individual download: $module (attempt $attempt/3)"
    if go mod download "$module"; then
      break
    fi
    if [ "$attempt" -eq 3 ]; then
      echo "Dependency remains unavailable: $module; stopping the image build." >&2
      exit 1
    fi
    sleep "$((attempt * 5))"
    attempt=$((attempt + 1))
  done
done < "$modules"

# Verify the normal project download command succeeds before allowing compilation.
echo 'Verifying the project module cache.'
go mod download
