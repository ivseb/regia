// Traduzione inglese di it/ai-native-adapters.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/ai-native-adapters";

export default {
  "ai.kind.anthropic_bedrock": "Anthropic via AWS Bedrock",
  "ai.kind.anthropic_bedrock.help":
    "Claude from your AWS account, in the region you choose (for example a European region). You need the region and a Bedrock API key or the access keys of an IAM user.",
  "ai.kind.anthropic_vertex": "Anthropic via Google Vertex AI",
  "ai.kind.anthropic_vertex.help":
    "Claude from your Google Cloud project, in the region you choose (for example europe-west8 or the eu multi-region). You need the region, the project and the JSON key of a service account.",
  "ai.kind.openai": "OpenAI",
  "ai.kind.openai.help": "GPT models through the OpenAI API: tools, reasoning and prompt caching. You need an API key.",
  "ai.kind.openai.url":
    "Leave empty for the standard address. Change it only if OpenAI gave you a different one, for example for data residency in Europe.",
  "ai.kind.gemini": "Google Gemini",
  "ai.kind.gemini.help":
    "Gemini models through the Google API: tools, reasoning and prompt caching. You need an API key, created in Google AI Studio.",
  "ai.kind.ollama": "Ollama",
  "ai.kind.ollama.help":
    "Models installed on your Ollama server: data stays on your network. The connection test lists the models and flags those that cannot use tools.",
  "ai.kind.ollama.url":
    "The Ollama server address, without /v1 (for example http://ollama.lan:11434). A key is needed only if Ollama sits behind a proxy that asks for one.",

  "ai.cfg6.test": "Test the connection",
  "ai.cfg6.testOk": "Connected in {ms} ms.",
  "ai.cfg6.testModel": "Model tested: {model} (token count, no cost).",
  "ai.cfg6.testNoTools":
    "Marked as without tools, because the service says so: {models}. With these models the assistant only writes summaries and drafts.",
  "ai.cfg6.noToolsTag": "no tools",
  "ai.cfg6.modelNoTools":
    "This model cannot use tools: the assistant does not read Regia's data and only writes summaries and drafts.",
  "ai.cfg6.baseUrlOptional": "Service address (optional)",
  "ai.cfg6.region": "Region",
  "ai.cfg6.regionAws":
    "The AWS region where the model runs. To keep data in Europe choose a European one, for example eu-central-1 (Frankfurt) or eu-south-1 (Milan), where the model is available.",
  "ai.cfg6.regionGcp":
    "The Vertex AI region. To keep data in Europe use a European region (for example europe-west8, Milan) or the eu multi-region.",
  "ai.cfg6.project": "Google Cloud project ID",
  "ai.cfg6.projectHelp": "Leave empty to take it from the service account key.",
  "ai.cfg6.awsCreds": "AWS credentials",
  "ai.cfg6.awsModeKey": "Bedrock API key",
  "ai.cfg6.awsModeIam": "IAM access keys",
  "ai.cfg6.awsApiKey": "Bedrock API key",
  "ai.cfg6.awsApiKeyHelp": "Created in the Amazon Bedrock console.",
  "ai.cfg6.awsKeyId": "Access key ID",
  "ai.cfg6.awsSecret": "Secret access key",
  "ai.cfg6.awsToken": "Session token (optional)",
  "ai.cfg6.awsTokenHelp":
    "Only for temporary credentials, which expire: for ongoing use prefer a dedicated IAM user allowed only to invoke models.",
  "ai.cfg6.serviceAccount": "Service account JSON key",
  "ai.cfg6.serviceAccountPlaceholder": '{"type": "service_account", …}',
  "ai.cfg6.serviceAccountHelp":
    "Paste the JSON key file of a service account with the Vertex AI User role. It is encrypted with the organization key and never shown again.",
  "ai.cfg6.credsSaved": "Credentials saved: leave empty to keep them",
  "ai.cfg6.priceHelpCloud":
    "On Bedrock and Vertex prices are the cloud's: if you leave them empty Regia estimates with Anthropic's list prices.",

  "ai.reason.auth": "The credentials are not valid or not authorized.",
  "ai.reason.forbidden": "The credentials cannot use this model in this region: check model access in the cloud.",
  "ai.reason.model_not_found": "The model does not exist, is not installed or is not available in this region.",
  "ai.reason.network": "The service does not answer: check the address and that the network reaches it.",
  "ai.reason.not_found": "The address is wrong: check the path.",
  "ai.reason.rate_limit": "Too many requests in a short time: try again shortly.",
  "ai.reason.billing":
    "The provider returned HTTP 402. Check credit and billing with the provider. The Regia monthly limit is separate. Calls are paused for five minutes after the refusal. A connection test can succeed while generation is paused.",
  "ai.reason.quota": "The provider's quota or credit is used up.",
  "ai.reason.tools_unsupported": "The model cannot use tools.",
  "ai.reason.provider_down": "The provider's service is not available right now.",
  "ai.reason.config": "The provider configuration is incomplete.",
  "ai.reason.bad_response": "The service's answer is not recognized: is it the right type?",
} satisfies Translation<typeof it>;
