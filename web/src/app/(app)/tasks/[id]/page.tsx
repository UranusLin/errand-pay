import { TaskConsole } from "./TaskConsole";

export const metadata = { title: "Task" };

export default async function TaskPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <TaskConsole id={id} />;
}
