curl -L --proto =https \
  -X POST "https://api.github.com/repos/$GITHUB_ORG/$GITHUB_REPO/rulesets" \
  -H "Accept: application/vnd.github+json" \
  -H "Authorization: Bearer $GITHUB_TOKEN" \
  -H "X-GitHub-Api-Version: 2022-11-28" \
  -H "content-type: application/json" \
  -d '{
    "name": "gh-standard-branch-ruleset-2",
    "target": "branch",
    "enforcement": "active",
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
          "~DEFAULT_BRANCH",
          "refs/heads/main",
          "refs/heads/dev"
        ],
        "exclude": []
      }
    },
    "rules": [
      {
        "type": "non_fast_forward"
      },
      {
        "type": "deletion"
      },
      {
        "type": "required_status_checks",
        "parameters": {
          "required_status_checks": [
            {
              "context": "Check / Test"
            }
          ],
          "strict_required_status_checks_policy": true
        }
      },
      {
        "type": "pull_request",
        "parameters": {
          "dismiss_stale_reviews_on_push": true,
          "require_code_owner_review": true,
          "require_last_push_approval": true,
          "required_approving_review_count": 1,
          "required_review_thread_resolution": true
        }
      }
    ]
  }'
