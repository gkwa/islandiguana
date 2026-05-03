# islandiguana

Recursively searches Markdown files by YAML front matter using yq expressions.

Extends subtleshrew with `--mutate` to edit matched files in place.

```sh
# find files where tags include "python"
islandiguana ./notes '.tags[] == "python"'

# find files in current directory where status is draft
islandiguana '.status == "draft"'

# find files up to 1 level deep
islandiguana --max-depth 1 ./notes '.tags[] == "python"'

# delete a front matter key from all matched files
islandiguana ./notes '.filetype == "product"' --mutate 'del(.filetype)'

# set a front matter value on matched files
islandiguana ./notes '.status == "draft"' --mutate '.status = "published"'

# append a tag to .tags idempotently (creates frontmatter if the file has none)
islandiguana ./notes 'true' --mutate '.tags = ((.tags // []) + ["python"] | unique)'

# pipe ripgrep matches and mutate each — 'true' is the no-op placeholder selector
rg -l 'pattern' ./notes --null | islandiguana ./notes 'true' --null-input --mutate '.tags = ((.tags // []) + ["python"] | unique)'

# pipe paths from find (no extension filter applied)
find ./notes -name "*.md" | islandiguana '.author == null'

# pipe null-delimited paths
find ./notes -print0 | islandiguana --null-input '.tags[] == "python"'

# output null-delimited paths for use with xargs
islandiguana -0 ./notes '.tags[] == "python"' | xargs -0 grep -l TODO

# skip the disk cache
islandiguana --no-cache ./notes '.priority > 3'
```
