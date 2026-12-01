import { ComingNext } from "@/components/ComingNext";

export const metadata = { title: "Approvals" };

export default function ApprovalsPage() {
  return (
    <ComingNext
      title="Approvals"
      what="Payments above your auto-approve threshold will wait here for you to approve or reject them."
      next="The threshold is set in your vault's rules."
    />
  );
}
