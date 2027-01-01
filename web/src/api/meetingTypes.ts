export type MeetingItem = {
  ordinal: number;
  element_id: string;
  key: string;
  title: string;
  state: string;
  is_mandatory: boolean;
  amount_cents: number | null;
  score: number | null;
  outcome: string | null;
  note: string | null;
  conditions: string | null;
  position: number | null;
  reviews: {
    type: string;
    stage: string;
    outcome: string | null;
    polarity: "positive" | "conditional" | "negative" | null;
  }[];
  requirements: { total: number; verified: number };
};
export type MeetingPackage = {
  id: string;
  title: string;
  body: string;
  scheduled_at: string;
  status: string;
  location: string;
  can_manage: boolean;
  items: MeetingItem[];
  total_cents: number;
};
export type MinutesResult = { key: string; title: string; space: string; created: boolean; linked: number };
