// Traduzione inglese di it/errors-ai.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/errors-ai";

export default {
  "errors.ai.risk_option_gone": "The proposed category is no longer among the configured ones.",

  "errors.ai.grc_map_subject": "Choose an evidence item or a control.",
  "errors.ai.grc_kind_invalid": "Unknown document type: policy or runbook.",
  "errors.ai.grc_source_invalid": "A draft starts from a control, a risk or a regulatory requirement.",
  "errors.validation.grc.evidence_not_linkable": "Rejected or revoked evidence cannot be linked.",
  "errors.validation.risk.notification_not_dora": "The DORA template applies only to notifications of the DORA scheme.",

  "errors.ai.impacts_request_only": "Impacts are proposed for a request.",
  "errors.ai.backtest_limit": "At most 100 requests per test.",
  "errors.validation.demand.ai_impacts_nothing": "Choose at least one proposal to create or discard.",

  "errors.ai.mcp_disabled":
    "The MCP server is not turned on in this organization: an administrator turns it on in Configuration → Artificial intelligence.",
  "errors.ai.stream_interrupted": "The answer stopped before the end: try again.",
  "errors.auth.token_required": "An API token is needed: Authorization: Bearer followed by the token.",

  "errors.ai.region_invalid":
    "Invalid region: for AWS for example eu-central-1, for Google Cloud europe-west8, eu or global.",
  "errors.ai.project_invalid": "Invalid Google Cloud project ID.",
  "errors.ai.fields_invalid": "Invalid form list.",

  "errors.ai.questionnaire_nothing": "This section has no unanswered questions to suggest answers for.",
  "errors.validation.reviews.section_unknown": "This section does not exist in the template.",
  "errors.validation.reviews.section_hidden": "The section is hidden by the answers given.",
  "errors.validation.reviews.ai_decisions_count": "From 1 to 200 decisions at a time.",
  "errors.validation.reviews.ai_proposal_gone":
    "The suggestion is gone: the question already has an answer or was suggested again.",
  "errors.validation.reviews.ai_proposal_empty": "The suggestion has no value: answer by hand.",

  "errors.ai.reasoning_invalid": "Invalid reasoning: automatic, low, medium or high.",

  "errors.ai.brief_timeout": "Generation timed out.",
  "errors.ai.brief_invalid": "Invalid excerpts or references.",
  "errors.ai.brief_incomplete": "Incomplete proposal. Shorten the text and retry.",
  "errors.ai.budget_insufficient":
    "The monthly AI budget is not enough for this request: try with less text or wait for next month. Everything else works as usual.",
  "errors.ai.card_action_invalid": "Unknown assistant action.",
  "errors.ai.discovery_budget":
    "This Discovery has reached its maximum spend for the month. Carry on by hand, or whoever manages it can raise the limit in “Meetings and material”.",
  "errors.ai.discovery_answer": "The AI’s answer could not be used. Try again.",
  "errors.ai.interview_answer": "The AI’s answer could not be used. Try again.",
  "errors.ai.interview_limit":
    "This conversation has reached its limit. The request is saved: carry on writing it yourself.",
  "errors.ai.draft_invalid": "Unknown draft type: comment, reply or description.",
  "errors.ai.draft_empty": "The draft is empty.",
  "errors.ai.hint_invalid": "Instructions too long: 500 characters at most.",
  "errors.ai.links_invalid": "Give between one and ten links.",
  "errors.ai.title_invalid": "Write a title of at least 3 characters.",
  "errors.ai.type_invalid": "Unknown item type.",
  "errors.ai.proposal_invalid": "It cannot be added: the item does not exist, is not visible or you cannot edit it.",

  "errors.ai.stories_epic_only": "Stories are proposed for an epic.",
  "errors.validation.work.ai_stories_nothing": "Choose at least one proposal to create or discard.",
  "errors.validation.work.ai_story_title": "The story title is empty.",
  "errors.validation.work.ai_story_criteria": "The acceptance criteria are empty.",
  "errors.validation.work.ai_story_points": "Points go from 0 (excluded) to 100.",

  "errors.wiki.not_found": "Page not found: it does not exist, was removed or belongs to someone else.",
  "errors.wiki.conflict": "The page changed in the meantime (maybe the assistant updated it). Reload it and try again.",
  "errors.wiki.not_owner": "The page belongs to someone else: you can only read it.",
  "errors.wiki.title_invalid": "Write a title (up to 120 characters).",
  "errors.wiki.title_taken": "You already have a page with this title.",
  "errors.wiki.body_invalid": "Text too long: up to 50,000 characters.",
  "errors.wiki.too_many": "The wiki already has 200 pages. Remove some.",
  "errors.wiki.version_invalid": "This version does not exist or is no longer kept.",
  "errors.wiki.undo_not_latest":
    "You can only undo the latest change of a page. For older ones, restore a version from the history.",
  "errors.wiki.add_invalid": "Choose an item or a text to add.",
  "errors.wiki.text_invalid": "Text too long: up to 8,000 characters.",
  "errors.wiki.space_required": "Choose the Knowledge space.",
  "errors.wiki.no_member": "The wiki belongs to people who work in the organization.",
  "errors.wiki.share_empty": "Choose at least one person or group.",
  "errors.wiki.share_self": "The page is already yours: choose other people.",
  "errors.wiki.share_member_invalid": "This person does not exist or is not active.",
  "errors.wiki.share_requester": "Portal requesters don't read the wiki: choose people who work in the organization.",
  "errors.wiki.share_group_invalid": "This group does not exist.",
  "errors.wiki.share_too_many": "At most 100 people and groups per page: use a group.",
  "errors.ai.wiki_running": "The wiki update is already running.",
  "errors.ai.wiki_no_tools": "The wiki model cannot use tools. An organization admin must choose another one.",

  "errors.ai.disabled": "AI is not turned on in this organization.",
  "errors.ai.not_configured": "No model is set: an organization administrator needs to complete the AI settings.",
  "errors.ai.budget_exhausted": "The monthly AI budget is used up: everything else works as usual.",
  "errors.ai.not_found": "Not found.",
  "errors.ai.forbidden": "Operation not allowed.",
  "errors.ai.provider_unknown": "Choose one of the configured providers.",
  "errors.ai.model_required": "Choose the model for the tier.",
  "errors.ai.enable_needs_model": "To turn AI on, set the model of at least one tier.",
  "errors.ai.retention_range": "Retention must be between 1 and 3650 days.",
  "errors.ai.budget_range": "Leave the budget empty or set it above zero.",
  "errors.ai.feature_unknown": "Unknown function.",
  "errors.ai.route_invalid": "To move a function, choose a tier, or a provider and a model.",
  "errors.ai.kind_unknown": "Provider type not available.",
  "errors.ai.kind_unavailable": "This provider type isn't available in this installation.",
  "errors.ai.name_required": "A name is required (80 characters at most).",
  "errors.ai.base_url_invalid": "The service address isn't valid.",
  "errors.ai.key_invalid": "The key isn't valid.",
  "errors.ai.key_required": "The provider key is required.",
  "errors.ai.key_unreadable": "The saved key can no longer be read: enter it again.",
  "errors.ai.too_many_models": "100 models at most.",
  "errors.ai.too_many_providers": "20 providers at most.",
  "errors.ai.price_range": "Price per million tokens between 0 and 10,000 dollars.",
  "errors.ai.provider_in_use": "A tier or a function uses this provider: change them before removing it.",
  "errors.ai.test_cases_story_only": "Test cases are proposed for a story.",
  "errors.ai.month_invalid": "The month isn't valid.",
  "errors.ai.yield_days_invalid": "The period isn't valid: 30, 90 or 365 days.",
  "errors.ai.items_invalid": "Choose at most 8 items.",
  "errors.ai.question_invalid": "Write a question (4,000 characters at most).",
  "errors.ai.proposal_decided": "This proposal has already been decided.",
  "errors.ai.provider_changed": "The AI provider settings changed. Reload them and run the test again.",
  "errors.ai.provider_billing": "Ask your administrator to check the AI provider’s credit and billing.",
  "errors.ai.provider_down":
    "The AI service isn’t responding right now: the computer that hosts it may be off. Nothing is lost, try again shortly.",
  "errors.ai.timeout": "The model took too long and stopped. Try again, perhaps with less text.",
  "errors.ai.provider_error": "The model provider returned an error ({reason}).",
} satisfies Translation<typeof it>;
