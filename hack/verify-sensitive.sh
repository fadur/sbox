#!/bin/sh

set -eu

content_pattern='-----BEGIN (OPENSSH|RSA|EC|DSA|PRIVATE) PRIVATE KEY-----|(^|[^A-Za-z0-9])(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{10,})|(^|[[:space:]])(client-certificate-data|client-key-data|certificate-authority-data):[[:space:]]+[A-Za-z0-9+/=]{40,}'
filename_pattern='(^|/)(kubeconfig|[^/]*\.kubeconfig|[^/]*\.kube-config|[^/]*\.kube\.ya?ml)$'

fail=0

if git ls-files | grep -E -q "${filename_pattern}"; then
	echo "sensitive check failed: a kubeconfig-like filename is tracked" >&2
	fail=1
fi

if git grep -I -E -q -e "${content_pattern}" -- .; then
	echo "sensitive check failed: tracked content matches a credential pattern" >&2
	fail=1
fi

if ! git diff --cached --quiet -- && git diff --cached --no-ext-diff | grep -E -q -e "${content_pattern}"; then
	echo "sensitive check failed: staged content matches a credential pattern" >&2
	fail=1
fi

if git log -p --all --no-ext-diff | grep -E -q -e "${content_pattern}"; then
	echo "sensitive check failed: Git history matches a credential pattern" >&2
	fail=1
fi

if [ "${fail}" -ne 0 ]; then
	exit 1
fi

echo "sensitive material check passed"
