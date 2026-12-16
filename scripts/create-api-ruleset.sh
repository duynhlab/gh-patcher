curl -L --proto =https \
  -X POST "https://api.github.com/repos/$GITHUB_ORG/$GITHUB_REPO/rulesets" \
  -H "Accept: application/vnd.github+json" \
  -H "Authorization: Bearer $GITHUB_TOKEN" \
  -H "X-GitHub-Api-Version: 2022-11-28" \
  -H "content-type: application/json" \
  -d '{
    "name": "gh-api-branch-ruleset",
    "target": "branch",
    "enforcement": "evaluate",
    "bypass_actors": [
      {
        "actor_id": 1,
        "actor_type": "OrganizationAdmin",
        "bypass_mode": "pull_request"
      },
      {
        "actor_id": 5,
        "actor_type": "RepositoryRole",
        "bypass_mode": "pull_request"
      }
    ],
    "conditions":{
      "ref_name":{
        "include":[
          "refs/heads/main"
        ],
        "exclude": []
      }
    },
    "rules": [
      {
        "type": "pull_request",
        "parameters": {
          "dismiss_stale_reviews_on_push": false,
          "require_code_owner_review": false,
          "require_last_push_approval": false,
          "required_approving_review_count": 3,
          "required_review_thread_resolution": false
        }
      }
    ]
  }'
