import { ComingNext } from "@/components/ComingNext";

export const metadata = { title: "Orders" };

export default function OrdersPage() {
  return (
    <ComingNext
      title="Orders"
      what="What the agent bought will be listed here, held in escrow until you confirm delivery or open a dispute."
      next="Orders appear once an agent completes its first purchase."
    />
  );
}
