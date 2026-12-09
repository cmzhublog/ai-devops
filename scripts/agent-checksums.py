#!/usr/bin/env python3
"""Package trusted local builds, never runtime identities; digests are not release signatures."""
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import tarfile

workspace = Path(__file__).resolve().parent.parent
root = workspace / '.local' / 'agent-dist'
artifacts = []
for architecture in ('amd64', 'arm64'):
    binary = root / f'agent-linux-{architecture}'
    if not binary.is_file():
        raise SystemExit(f'Missing {binary.name}; build both architectures first')
    artifacts.append(binary)
    archive = root / f'ai-devops-agent-linux-{architecture}.tar.gz'
    prefix = f'ai-devops-agent-linux-{architecture}'
    content = {
        'agent': (binary.read_bytes(), 0o755),
        'install.sh': ((workspace / 'deploy/agent/install.sh').read_bytes(), 0o755),
        'ai-devops-agent.service': ((workspace / 'deploy/agent/ai-devops-agent.service').read_bytes(), 0o644),
        'config.example.json': ((workspace / 'deploy/agent/config.example.json').read_bytes(), 0o644),
        'SHA256SUMS': ((sha256(binary.read_bytes()).hexdigest() + '  agent\n').encode(), 0o644),
    }
    with tarfile.open(archive, 'w:gz') as package:
        for name, (data, mode) in content.items():
            entry = tarfile.TarInfo(f'{prefix}/{name}')
            entry.size, entry.mode, entry.mtime = len(data), mode, 0
            package.addfile(entry, BytesIO(data))
    artifacts.append(archive)
(root / 'SHA256SUMS').write_text(''.join(
    f'{sha256(path.read_bytes()).hexdigest()}  {path.name}\n' for path in artifacts
))
print('Agent binaries, bootstrap packages and SHA256SUMS written to .local/agent-dist (not release-signed).')
