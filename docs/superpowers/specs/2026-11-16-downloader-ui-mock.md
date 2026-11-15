# Downloader UI Mock

## Goal

Render a browser mock of a bulk video and subtitle downloader for the KissAsia sample flow.

## Behavior

- Paste a drama URL and click Fetch Episodes.
- Derive the site origin from the entered HTTPS URL instead of hard-coding one domain.
- Accept both `https://kissasia.be/drama/guardians-of-the-dafeng/` and `https://kissasia.be/drama/blossom-in-darkness` as sample inputs.
- Show the drama title and available episodes.
- Allow selecting individual episodes or all episodes.
- Choose subtitle language and download location.
- Display the folder that will be created under the selected location.
- Keep download execution out of this mock.

## Constraints

- Use sample data only.
- Keep the mock local and dependency-free.
- Preserve the future shared-core boundary for CLI and desktop clients.
