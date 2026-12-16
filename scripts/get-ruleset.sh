curl -L --proto =https \
  -X GET "https://api.github.com/repos/$GITHUB_ORG/$GITHUB_REPO/rulesets/$GITHUB_RULESET_ID" \
  -H "Accept: application/vnd.github+json" \
  -H "Authorization: Bearer $GITHUB_TOKEN" \
  -H "X-GitHub-Api-Version: 2022-11-28"
