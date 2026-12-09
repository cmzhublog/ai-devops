"""Release safety: do not roll out on failed migration or delete a running Job."""
import argparse
import importlib.util
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

import yaml

spec = importlib.util.spec_from_file_location('deploy_k8s', Path(__file__).with_name('deploy-k8s.py'))
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)


class ReleaseSafetyTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        root = Path(__file__).resolve().parent.parent
        cls.rendered = subprocess.check_output(['kubectl', 'kustomize', str(root / 'deploy/k8s/overlays/production')], text=True)
        cls.configured = cls.rendered.replace('registry.example.com/', 'registry.company.test/').replace('REPLACE_WITH_COMMIT', 'test123').replace('ops.example.com', 'ops.company.test')

    def options(self):
        return argparse.Namespace(directory='deploy/k8s/overlays/production', render_only=False, context='isolated-test', bootstrap=False)

    def test_missing_context_makes_no_cluster_writes(self):
        args = self.options()
        args.context = None
        with patch.object(deploy, 'run', return_value=self.configured) as run:
            with self.assertRaisesRegex(ValueError, 'context'):
                deploy.release(args)
            self.assertEqual(run.call_count, 1)

    def test_example_configuration_makes_no_cluster_writes(self):
        with patch.object(deploy, 'run', return_value=self.rendered) as run:
            with self.assertRaisesRegex(ValueError, 'replace example'):
                deploy.release(self.options())
            self.assertEqual(run.call_count, 1)

    def execute_release(self, failure=None, bootstrap=False):
        events = []

        def fake(args, *, data=None):
            if args[1] == 'kustomize':
                return self.configured
            # Every command with cluster access must pin the requested context.
            self.assertEqual(args[1:3], ['--context', 'isolated-test'])
            if 'apply' in args:
                values = list(yaml.safe_load_all(Path(args[-1]).read_text()))
                events.extend(item['kind'] + ':' + item['metadata']['name'] for item in values)
            if 'get' in args and 'job' in args:
                if failure == 'active' and '--ignore-not-found=true' in args:
                    return '{"status":{"active":1}}'
                if '--ignore-not-found=true' in args:
                    return ''
                condition = 'Failed' if failure == 'migration' else 'Complete'
                return '{"status":{"conditions":[{"type":"' + condition + '","status":"True"}]}}'
            if 'delete' in args:
                events.append('delete')
            return ''

        with patch.object(deploy, 'run', side_effect=fake):
            if failure:
                with self.assertRaises((ValueError, subprocess.CalledProcessError)):
                    deploy.release(argparse.Namespace(directory='test', render_only=False, context='isolated-test', bootstrap=bootstrap))
            else:
                deploy.release(argparse.Namespace(directory='test', render_only=False, context='isolated-test', bootstrap=bootstrap))
        return events

    def test_failed_migration_never_applies_deployments(self):
        events = self.execute_release('migration')
        self.assertIn('Job:ai-devops-migrate', events)
        self.assertFalse(any(item.startswith('Deployment:') for item in events))

    def test_active_job_is_not_deleted_or_replaced(self):
        events = self.execute_release('active')
        self.assertNotIn('delete', events)
        self.assertFalse(any(item.startswith('Job:') or item.startswith('Deployment:') for item in events))

    def test_bootstrap_is_explicit_and_precedes_workloads(self):
        without = self.execute_release()
        self.assertNotIn('Job:ai-devops-bootstrap', without)
        with_bootstrap = self.execute_release(bootstrap=True)
        self.assertLess(with_bootstrap.index('Job:ai-devops-migrate'), with_bootstrap.index('Job:ai-devops-bootstrap'))
        self.assertLess(with_bootstrap.index('Job:ai-devops-bootstrap'), with_bootstrap.index('Deployment:ai-devops'))


if __name__ == '__main__':
    unittest.main()
