# 0051. Tag planning applications by type of work with gpt-oss-120b on Azure OpenAI

Date: 2026-12-05

## Status

Accepted

Design detail and acceptance criteria live in GitHub issue #1477. The eval set, `cmd/tageval` and the full eval output are in PR #1484.

## Context

Builders and other trades want alerts for the work they do, not for every application in an area. The keyword filter (GH#1090, #1104) matched regular expressions against descriptions and was removed in epic `tc-t096i` because its recall was too low. Planning descriptions rarely name the room or the trade, so keyword matching cannot reach useful recall. An LLM that reads the description and names the work can.

This targets trades and property professionals. Point 3 of [memo 0008](../memo/0008-marketing-channels-low-cac.md) said "Property professionals: deprioritise for now". This ADR reverses that point.

The owner set a cost limit of 0.01p per application, which is $0.12 per 1,000. Prod ingests about 43,000 applications a month. 44% of them have an `app_type` that names the work and need no LLM call.

## Decision

1. **Provider.** Azure OpenAI, one AIServices account per environment, Global Standard deployment. Auth is managed identity with the Cognitive Services User role. No API keys. No OpenAI SDK: a stdlib `net/http` client in `api-go/internal/tagging` calls `chat/completions` with a strict `json_schema` response format, 25 applications per request.
2. **Model.** `gpt-oss-120b` (model format OpenAI-OSS, version 4) with `reasoning_effort: low`.
3. **App-type gate.** `Trees`, `Conditions`, `Amendment`, `Advertising` and `Telecoms` are tagged from `app_type` with no LLM call. `Heritage` gets `listed_building` plus LLM tags. `Full`, `Outline`, `Other` and NULL get LLM tags only. The LLM vocabulary has 29 tags.
4. **Payload rule.** Only the redacted description and its batch number reach the model, as `promptItem{N, Text}`. The request builder accepts nothing else, so no address, reference, UID, authority or coordinates can be sent. `Redact` replaces UK postcodes and numbered street addresses with `[address]`.

### Alternatives considered

| Option | Why not |
|---|---|
| Claude Haiku | Outside the Azure subscription: separate billing and separate auth |
| OpenRouter open-weight models | A third-party processor and API keys |
| Self-hosting on Azure Container Apps | A GPU standing cost, against a pay-per-token budget of a few dollars a month |
| Keyword baseline (the removed regex and full-text filter) | Micro-F1 0.409 in the eval, against 0.868 for the model |
| `gpt-5-nano`, `gpt-4.1-nano`, `gpt-5.4-nano` | Not evaluated, see below |

### Why the nano models were not evaluated

Dev has 0 Global Standard quota for `gpt-5-nano`, `gpt-4.1-nano` and `gpt-5.4-nano`. Data Zone Standard in EU regions also has 0 for the first two. Only Batch has quota, and Batch cannot return results inside a poll run.

| Model | Retires | Input $/1M | Output $/1M |
|---|---|---:|---:|
| `gpt-oss-120b` | 2027-09-15 | 0.15 | 0.60 |
| `gpt-5-nano` | 2027-02-09 | 0.05 | 0.40 |
| `gpt-4.1-nano` | 2027-04-14 | 0.10 | 0.40 |
| `gpt-5.4-nano` | 2027-09-21 | 0.20 | 1.25 |

Retirement dates are from `az cognitiveservices model list -l uksouth` on 2026-12-05. Prices are the Global list prices for `uksouth`. `gpt-5-nano` and `gpt-4.1-nano` would force a model migration within months. `gpt-5.4-nano` costs about twice as much as `gpt-oss-120b`. The estimated saving from any nano model was about $0.50 a month, which does not justify waiting for quota.

### The eval

445 rows of redacted prod descriptions, 29 LLM tags:

- 300 random LLM-eligible descriptions with a `start_date` in the last 90 days.
- 145 keyword-selected rows, so that every tag has at least 10 examples.

The labels were made by a Claude Opus 5.5 subagent that followed the vocabulary and the owner-approved labelling rules. No person labelled rows. PR #1484 listed 50 random rows and every row the labeller marked unsure for owner review. The owner approved the labelling rules and accepted the tested quality without label corrections. The scores therefore measure agreement with Opus 5.5 labels, not with a person.

Run 2 is the run this decision rests on:

| Metric | `gpt-oss-120b` | Keyword baseline |
|---|---:|---:|
| Micro-F1 (all rows) | 0.868 | 0.409 |
| Dwelling count exact match | 0.971 (432 of 445) | n/a |
| Failed or truncated batches | 0 | n/a |
| Input tokens, 445 rows | 30,620 | n/a |
| Output tokens, 445 rows | 30,845 | n/a |
| Cost per 1,000 applications | $0.0519 (limit $0.12) | n/a |

Run 1, before the rule change below, scored micro-F1 0.866 at $0.0508 per 1,000.

Per-tag F1, run 2. "All" is 445 rows. "Random" is the 300 random rows. The baseline scores 0 on most tags because the removed filter had no terms for them.

| Tag | All n | Model | Baseline | Random n | Model | Baseline |
|---|---:|---:|---:|---:|---:|---:|
| rear_side_extension | 127 | 0.951 | 0.849 | 93 | 0.944 | 0.838 |
| conservatory | 16 | 0.938 | 0.634 | 2 | 0.500 | 0.308 |
| front_extension_porch | 35 | 0.912 | 0.596 | 29 | 0.909 | 0.558 |
| loft_dormer | 34 | 0.892 | 0.925 | 24 | 0.894 | 0.913 |
| roof_works | 27 | 0.786 | 0.000 | 16 | 0.811 | 0.000 |
| garage_conversion | 19 | 0.947 | 0.643 | 17 | 0.941 | 0.583 |
| outbuilding | 35 | 0.812 | 0.536 | 29 | 0.807 | 0.609 |
| basement | 14 | 0.815 | 0.933 | 1 | 0.667 | 1.000 |
| new_dwellings | 46 | 0.887 | 0.482 | 30 | 0.885 | 0.542 |
| flat_conversion | 28 | 0.622 | 0.766 | 4 | 0.500 | 0.667 |
| change_of_use | 52 | 0.841 | 0.000 | 29 | 0.877 | 0.000 |
| demolition | 29 | 0.820 | 0.725 | 24 | 0.784 | 0.727 |
| windows_doors | 63 | 0.806 | 0.000 | 45 | 0.822 | 0.000 |
| shopfront | 16 | 0.941 | 0.000 | 4 | 1.000 | 0.000 |
| external_walls | 23 | 0.920 | 0.000 | 8 | 0.842 | 0.000 |
| solar_pv | 34 | 0.986 | 0.000 | 13 | 0.963 | 0.000 |
| heat_pump | 19 | 1.000 | 0.000 | 6 | 1.000 | 0.000 |
| ev_charging | 17 | 0.971 | 0.000 | 0 | n/a | n/a |
| battery_storage | 18 | 1.000 | 0.000 | 2 | 1.000 | 0.000 |
| driveway_access | 28 | 0.800 | 0.000 | 20 | 0.737 | 0.000 |
| boundary | 28 | 0.889 | 0.000 | 20 | 0.927 | 0.000 |
| garden_landscaping | 33 | 0.871 | 0.256 | 25 | 0.851 | 0.333 |
| internal_alterations | 23 | 0.636 | 0.000 | 10 | 0.692 | 0.000 |
| commercial | 16 | 0.706 | 0.000 | 11 | 0.720 | 0.000 |
| agricultural | 10 | 0.778 | 0.000 | 10 | 0.778 | 0.000 |
| trees | 17 | 1.000 | 0.000 | 3 | 1.000 | 0.000 |
| telecoms | 15 | 1.000 | 0.000 | 3 | 1.000 | 0.000 |
| advertising | 18 | 0.848 | 0.000 | 3 | 1.000 | 0.000 |
| other | 22 | 0.609 | 0.178 | 22 | 0.651 | 0.257 |

### The model choice rule, changed once and waived once

The rule in the issue, set before any run: the cheapest deployment within 0.02 micro-F1 of the best, with micro-F1 >= 0.80, an F1 above the keyword baseline for every tag with >= 10 examples, and a cost <= $0.12 per 1,000.

1. **Run 1 failed** the baseline condition on `basement`, `flat_conversion` and `demolition`.
2. **Owner decision 1, after run 1.** The `demolition` definition lost "or a large part of one", because it conflicted with the approved labelling rule that limits `demolition` to a whole building. The baseline comparison moved to the random rows only, for tags with >= 10 random rows, because the keyword-selected rows were picked with the baseline's own words and so favour it.
3. **Run 2 failed only `loft_dormer`**: 0.894 against 0.913 on 24 random rows. The model and the baseline each found 21 of 24. The model had 2 false positives and the baseline 1, so the gap is one row.
4. **Owner decision 2, 2026-12-05.** Accept the tested quality, choose `gpt-oss-120b` and waive the `loft_dormer` gap.

Both decisions were made after the results were seen. The rule was not met as first written, nor as amended. The waiver rests on two facts. Between runs, with almost no prompt change, per-tag F1 moved by up to 0.14, so the output is not deterministic and a one-row gap on 24 rows is inside that noise. The model also beats the baseline on micro-F1 by 0.46 and scores above 0 on 17 tags where the baseline has no terms.

## Consequences

- **Payload is treated as not personal data.** It is planning data, not user data. In a prod sample of 11,864 descriptions before redaction, 1.3% held a street address, 0.25% a postcode and 0.03% a titled name. `Redact` is case-insensitive on purpose: on 9,994 prod descriptions it over-redacts 9 (0.09%), which costs almost nothing, and a missed address is worse than an extra `[address]`. Global Standard can process requests outside the UK. That is acceptable only because the payload is not personal data. Any change that adds a field to `promptItem` needs a new decision.
- **Cost.** No standing cost: pay per token, no PTU, no private endpoint, no Foundry hub. At run 2 rates, all new LLM-eligible applications cost about $1.25 a month. A budget alert and a per-run request cap come in PR 3.
- **Rollout.** Tagging is off by default (`TAGGING_ENABLED=false`) and is switched on per environment by a config PR.
- **Failure behaviour.** Notifications are strict: a Pro zone with a work filter excludes an untagged application, because the owner prefers an occasional missed application to noise. The skipped alert is not re-sent when backfill tags the row later. Browse is strict too: untagged rows do not match a tag filter.
- **Update 2026-12-09.** This reverses the earlier decision that notifications fail open for untagged applications.
- **Vocabulary changes** bump `CurrentVersion`, and the backfill re-tags rows with an older version.
- **Model retirement.** `gpt-oss-120b` retires on 2027-09-15. Before then, `tageval` must be re-run against a replacement deployment and a new model chosen.
- **Known weak tags** (F1 below 0.75 on all rows in run 2): `flat_conversion` 0.622, `internal_alterations` 0.636, `commercial` 0.706, `other` 0.609. Filters on these tags will miss or over-include more often than the rest.
- **Small, non-deterministic eval.** Per-tag scores on 10 to 30 rows carry about one row of noise, and the labels are Opus 5.5 labels. A re-run can move a tag across a threshold without any change.
- **Legal.** The owner must update the privacy policy and the terms (`/legal`) before go-live, to name Azure OpenAI as a processor of description text and to say that tags can be wrong or miss applications.
