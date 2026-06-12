# GitLab Releases

For this feature, at least GitLab v11.7 is required. GitLab 11.7 introduces [Releases][1] to create release entries
(much like GitHub), including release assets. Releases are attached to an existing Git tag, so make sure the [Git
part][2] is configured correctly.

[GitLab releases][1] work just like GitHub releases:

- Configure `gitlab.release: true`.
- Obtain a [personal access token][3] (release-it needs the `api` and `self_rotate` scopes).
- Make sure the token is [available as an environment variable][4].

GitLab Releases do not support pre-releases or drafts.

## Configuration options

| Option                               | Description                                                                 |
| :----------------------------------- | :-------------------------------------------------------------------------- |
| `gitlab.release`                     | Set to `false` to skip the GitLab publish step                              |
| `gitlab.releaseName`                 | Set the release name (default: `Release ${version}`)                        |
| `gitlab.releaseNotes`                | Override the release notes with custom notes                                |
| `gitlab.milestones`                  | Associate one or more milestones with a GitLab release                      |
| `gitlab.tokenRef`                    | GitLab token environment variable name (default: `GITLAB_TOKEN`)            |
| `gitlab.tokenHeader`                 | HTTP header name for the GitLab token (default: `Private-Token`)            |
| `gitlab.certificateAuthorityFile`    | Path of the GitLab CA file for self-hosted installations                    |
| `gitlab.certificateAuthorityFileRef` | GitLab CA file environment variable name (default: `CI_SERVER_TLS_CA_FILE`) |
| `gitlab.secure`                      | Set to `false` to disable server certificate verification (default: `null`) |
| `gitlab.assets`                      | Glob pattern path to assets to add to the GitLab release                    |
| `gitlab.origin`                      | Base URL to use for the GitLab API (default: `https://${repo.host}`)        |
| `gitlab.skipChecks`                  | Skip checks on `GITLAB_TOKEN` environment variable and milestone(s)         |

## Prerequisite checks

First, release-it will check whether the `GITLAB_TOKEN` environment variable is set. Otherwise it will throw an error
and exit. Then, it will authenticate, and verify whether the current user is a collaborator and authorized to publish a
release.

To skip these checks, use `gitlab.skipChecks`.

## Release notes

By default, the output of `git.changelog` is used for the GitLab release notes. This is the printed `Changelog: ...`
when release-it boots. This can be overridden with the `gitlab.releaseNotes` option to customize the release notes for
the GitLab release. This will be invoked just before the actual GitLab release itself.

The value can either be a string or a function but a function is only supported when configuring release-it using
`.release-it.js` or `.release-it.cjs` file.

When the value is a string, it's executed as a shell script. Make sure it outputs to `stdout`. An example:

```json
{
  "gitlab": {
    "release": true,
    "releaseNotes": "generate-release-notes.sh ${latestVersion} ${version}"
  }
}
```

When the value is a function, it's executed with a single `context` parameter that contains the plugin context. The
function can also be `async`. Make sure that it returns a string value. An example:

```js
{
  gitlab: {
    release: true,
    releaseNotes(context) {
      // Remove the first, redundant line with version and date.
      return context.changelog.split('\n').slice(1).join('\n');
    }
  }
}
```

See [Changelog][5] for more information about generating changelogs/release notes.

## Milestones

To associate one or more milestones with a GitLab release, set the `gitlab.milestones` option to an array of the titles
of the corresponding milestones, for example:

```json
{
  "gitlab": {
    "release": true,
    "milestones": ["${version}"]
  }
}
```

Note that creating a GitLab release will fail if one of the given milestones does not exist. release-it will check this
before doing the release. To skip this check, use `gitlab.skipChecks`.

## Attach binary assets

To upload binary release assets with a GitLab release (such as compiled executables, minified scripts, documentation),
provide one or more glob patterns for the `gitlab.assets` option. After the release, the assets are available to
download from the project's releases page. Example:

```json
{
  "gitlab": {
    "release": true,
    "assets": ["dist/*.dmg"]
  }
}
```

Version 17.2 of Gitlab [started enforcing a new URL format][6] for uploaded assets. If you are using this version (or
later), you should set the `useIdsForUrls` flag to `true`:

```json
{
  "gitlab": {
    "release": true,
    "useIdsForUrls": true,
    "assets": ["dist/*.dmg"]
  }
}
```

### Asset Location

By default release assets are uploaded to the project's Markdown uploads API. If you want to use GitLab's Generic
packages Repository set `useGenericPackageRepositoryForAssets` flag to true. `useIdsForUrls` is ignored from this API.
You can set the package name to be uploaded to using `genericPackageRepositoryName` by default the name is `release-it`.

```json
{
  "gitlab": {
    "release": true,
    "useGenericPackageRepositoryForAssets": true,
    "genericPackageRepositoryName": "release-it",
    "assets": ["dist/*.dmg"]
  }
}
```

## Origin

The `origin` can be set to a string such as `"http://example.org:3000"` to use a different origin from what would be
derived from the Git url (e.g. to use `http` over the default `https://${repo.host}`).

## Private CA Authority

If you're running your own GitLab instance with an HTTPS certificate issued by a private certificate Authority, you can
configure the root CA certificate in several ways.

### Using a CA file path

Set `certificateAuthorityFile` to the path of the root CA certificate:

```json
{
  "gitlab": {
    "release": true,
    "certificateAuthorityFile": "./my-root-ca.crt"
  }
}
```

### Using an environment variable (CI)

In CI pipelines, it's often more practical to reference an environment variable that points to the CA file. Use
`certificateAuthorityFileRef` to specify the name of the environment variable:

```json
{
  "gitlab": {
    "release": true,
    "certificateAuthorityFileRef": "MY_CA_FILE"
  }
}
```

If `certificateAuthorityFileRef` is not set, the `CI_SERVER_TLS_CA_FILE` environment variable is checked by default.
This variable is [set automatically by GitLab CI][7] when a custom CA certificate is configured on the GitLab instance,
so in most GitLab CI pipelines no additional configuration is needed.

Example for `.gitlab-ci.yml`:

```yaml
release:
  script:
    - npx release-it
  variables:
    MY_CA_FILE: /etc/ssl/certs/my-private-root-ca.crt
```

### Disabling certificate verification

Alternatively, if you want to disable the server certificate verification entirely, set `secure` to `false`:

```json
{
  "gitlab": {
    "release": true,
    "secure": false
  }
}
```

> [!WARNING]
> Setting `secure` to `false` disables TLS certificate verification. This makes the connection vulnerable to
> man-in-the-middle attacks. Only use this for trusted networks or as a temporary workaround. Providing the CA
> certificate via `certificateAuthorityFile` is the recommended approach.

The `secure` option is passed down to the `fetch` agent as the `connect.rejectUnauthorized` option. By default (`null`),
Node.js standard TLS verification is used.

## Update the latest release

The latest GitLab release can be updated, e.g. to update the releases notes or add release assets.

- Use `--no-increment` to skip updating the version.
- Use `--no-git` to skip Git actions.
- Use `--no-npm` to skip publishing to npm if there's a `package.json`.

Use the other options to update the release, such as `--gitlab.assets` to add assets.

Example command to add assets to the latest release:

```bash
release-it --no-increment --no-git --gitlab.release --gitlab.assets=*.zip
```

[1]: https://docs.gitlab.com/api/releases/
[2]: ./git.md
[3]: https://docs.gitlab.com/user/profile/personal_access_tokens/
[4]: ./environment-variables.md
[5]: ./changelog.md
[6]: https://gitlab.com/gitlab-org/gitlab/-/merge_requests/156939
[7]: https://docs.gitlab.com/ee/ci/variables/predefined_variables.html
