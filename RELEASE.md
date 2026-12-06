# Maintainer release guide

Create a public GitHub repository named `VirtualBlend` without initializing it, then upload the contents of this source package (including the hidden `.github` directory). Set the repository description to:

> Open-source Windows audio mixer with per-app audio capture, microphone boost, RNNoise AI noise reduction and VB-CABLE virtual microphone output.

From the extracted source directory, with Git installed:

```bash
git init
git add .
git commit -m "Initial open-source release of VirtualBlend"
git branch -M main
git remote add origin https://github.com/YOUR-USERNAME/VirtualBlend.git
git push -u origin main
git tag v2.5.0
git push origin v2.5.0
```

Replace `YOUR-USERNAME` with your GitHub account name. The included workflow tests and builds on Windows, uploads the build artifact, and creates a release when a `v*` tag is pushed. Ensure GitHub Actions is enabled and repository/org policies allow the release job's `contents: write` permission.

Alternatively, create a release manually from the Releases tab, select or create the tag `v2.5.0`, and attach the separately supplied `VirtualBlend.exe`, `SHA256.txt` and `THIRD-PARTY-NOTICES.txt`. Do not create the same release both manually and via the workflow. The executable is unsigned. GitHub generates source archives from the tagged source automatically.

The release workflow is provided but has not yet been run on GitHub.
