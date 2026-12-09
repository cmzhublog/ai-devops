#!/usr/bin/env python3
"""Render a Kustomize release, migrate first, then roll out workloads. Never creates secrets."""
import argparse
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time

import yaml


def run(args, *, data=None):
    return subprocess.run(args, input=data, text=True, check=True, capture_output=True).stdout


def wait_job(kubectl, name):
    deadline = time.monotonic() + 660
    while time.monotonic() < deadline:
        status = json.loads(run(kubectl + ['get', 'job', name, '-o', 'json'])).get('status', {})
        for condition in status.get('conditions', []):
            if condition.get('status') != 'True':
                continue
            if condition.get('type') == 'Failed':
                raise ValueError(f'{name} failed; inspect Job logs before retrying; no further rollout was performed')
            if condition.get('type') == 'Complete':
                print(f'job/{name} completed', flush=True)
                return
        time.sleep(2)
    raise ValueError(f'{name} did not complete before the release timeout')


def dump(documents):
    return yaml.safe_dump_all(documents, sort_keys=False, allow_unicode=True)


def release(args):
    rendered = run(['kubectl', 'kustomize', str(Path(args.directory).resolve())])
    documents = [item for item in yaml.safe_load_all(rendered) if item]
    if args.render_only:
        sys.stdout.write(rendered)
        return
    if not args.context:
        raise ValueError('--context is required for deployment; no implicit current-context writes')
    # An incomplete example must fail before making any cluster changes.
    if any(marker in rendered for marker in ['REPLACE_WITH_COMMIT', 'registry.example.com/', 'ops.example.com']):
        raise ValueError('replace example image references, origins and gateway hostnames before deployment')
    namespaces = [item['metadata']['name'] for item in documents if item['kind'] == 'Namespace']
    if len(namespaces) != 1:
        raise ValueError('release must contain exactly one Namespace')
    namespace = namespaces[0]
    kubectl = ['kubectl', '--context', args.context, '--namespace', namespace, '--request-timeout=20s']
    jobs = {item['metadata']['labels']['app.kubernetes.io/component']: item for item in documents if item['kind'] == 'Job'}
    if set(jobs) != {'migrate', 'bootstrap'}:
        raise ValueError('release must contain migrate and bootstrap Jobs')
    workloads = [item for item in documents if item['kind'] == 'Deployment']
    foundation = [item for item in documents if item['kind'] not in {'Job', 'Deployment'}]
    if any(item['kind'] in {'StatefulSet', 'Secret'} for item in foundation):
        raise ValueError('database and secrets must be provisioned separately before this release')
    # Keep rendered nonsecret files private and remove them on either success or failure.
    with tempfile.TemporaryDirectory(prefix='ai-devops-k8s-') as temp:
        output = Path(temp)
        for name, values in [('foundation', foundation), ('workloads', workloads)]:
            (output / (name + '.yaml')).write_text(dump(values))
        print(f'Deploying context={args.context} namespace={namespace}', flush=True)
        print(run(kubectl + ['apply', '-f', str(output / 'foundation.yaml')]), end='', flush=True)
        required = {'ai-devops-database', 'ai-devops-cloud-keyring', 'ai-devops-server-trust', 'ai-devops-machine-ca', 'ai-devops-gateway-tls'}
        if args.bootstrap:
            required.add('ai-devops-bootstrap')
        for name in sorted(required):
            # Check existence only, never emit or persist secret values.
            run(kubectl + ['get', 'secret', name, '-o', 'name'])
        for component in ['migrate'] + (['bootstrap'] if args.bootstrap else []):
            job = jobs[component]
            name = job['metadata']['name']
            previous = run(kubectl + ['get', 'job', name, '--ignore-not-found=true', '-o', 'json'])
            if previous.strip():
                status = json.loads(previous).get('status', {})
                terminal = any(c.get('status') == 'True' and c.get('type') in {'Complete', 'Failed'} for c in status.get('conditions', []))
                if status.get('active', 0) or not terminal:
                    raise ValueError(f'{name} is still running; serialize releases and inspect it first')
                print(run(kubectl + ['delete', 'job', name, '--wait=true', '--timeout=60s']), end='', flush=True)
            path = output / (component + '.yaml')
            path.write_text(dump([job]))
            print(run(kubectl + ['apply', '-f', str(path)]), end='', flush=True)
            wait_job(kubectl, name)
        print(run(kubectl + ['apply', '-f', str(output / 'workloads.yaml')]), end='', flush=True)
        for item in workloads:
            print(run(kubectl + ['rollout', 'status', 'deployment/' + item['metadata']['name'], '--timeout=600s', '--request-timeout=610s']), end='', flush=True)
        print('Release completed; run HTTPS and authorization smoke checks against the real domains.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--directory', default='deploy/k8s/overlays/production')
    parser.add_argument('--context', help='explicit Kubernetes context for all writes')
    parser.add_argument('--bootstrap', action='store_true', help='first installation only: initialize admin if empty')
    parser.add_argument('--render-only', action='store_true', help='print manifests without accessing a cluster')
    args = parser.parse_args()
    try:
        release(args)
    except subprocess.CalledProcessError as error:
        # Commands never contain credentials, but avoid reflecting arbitrary cluster error contents.
        print('Kubernetes command failed; release stopped. Some resources or migrations may already be applied. Inspect the selected context, resource status and Job logs.', file=sys.stderr)
        return error.returncode or 1
    except (OSError, ValueError, yaml.YAMLError) as error:
        print(str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
