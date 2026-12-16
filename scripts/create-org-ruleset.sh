curl -L --proto =https \
  -X POST \
  -H "Accept: application/vnd.github+json" \
  -H "Authorization: Bearer $GITHUB_TOKEN"\
  -H "X-GitHub-Api-Version: 2022-11-28" \
  https://api.github.com/orgs/nguyentranbao-org/rulesets \
  -d '{"name":"super cool ruleset","target":"branch","bypass_actors":[{"actor_id":234,"actor_type":"Team"}],"conditions":{"repository_name":{"include":["refs/heads/main","refs/heads/master"]},"ref_name":{"include":["refs/heads/main","refs/heads/master"],"exclude":["refs/heads/dev*"]}},"rules":[{"type":"commit_author_email_pattern","parameters":{"operator":"contains","pattern":"github"}}]}'
