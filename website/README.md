# VirtualBlend website

A responsive English and Danish product landing page built with plain HTML, CSS and JavaScript. No build step or npm dependencies.

## Run locally

Open index.html directly, or serve this directory:

    python -m http.server 8080 --directory website

Then visit http://localhost:8080 from the repository root.

## Languages

English is available at index.html and Danish at da/index.html. Both are complete static pages sharing CSS, JavaScript and assets. EN/DA links work without JavaScript; with JavaScript they preserve the current section. Documentation links point to the existing English documents. No automatic language redirect is used.

## Deploy

Use website as the publishing/output directory in your static hosting service. No build command is needed. For GitHub Pages, configure a GitHub Actions Pages workflow that uploads this directory (the branch-source option supports only the root or /docs). Deployment is not enabled by these files.

## Releases

Download buttons default to the verified v2.9.4 release asset. The page also attempts to read the latest non-prerelease release from the public GitHub REST API, selecting the matching Windows executable and updating the displayed version and size. If the API fails or no matching asset exists, the fallback stays available. Update the fallback URL and version in index.html and da/index.html if needed.

The visual mixer and camera scenes are illustrative website graphics, not actual screenshots. Feature descriptions are based on the project README, manual and camera documentation; update them when product behavior changes. The website has no analytics, external fonts or trackers. The optional GitHub API request retrieves public release metadata.

The website does not change application source files, releases or hosting configuration.
