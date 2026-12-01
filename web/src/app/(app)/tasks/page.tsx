import { ComingNext } from "@/components/ComingNext";

export const metadata = { title: "Tasks" };

export default function TasksPage() {
  return (
    <ComingNext
      title="Tasks"
      what="Each errand you give the agent will appear here with its budget, what it has committed so far, its expiry and its throwaway session key."
      next="For now, set up your vault: fund it, set the daily limit and allow the payees the agent may pay."
    />
  );
}
