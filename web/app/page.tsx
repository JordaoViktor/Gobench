import { BenchmarkApp } from "@/components/benchmark-app";

export const dynamic = "force-dynamic";

export default function Home() {
  const demoUrl = process.env.GOBENCH_DEMO_URL ?? "http://localhost:8081/demo/ok";
  return <BenchmarkApp demoUrl={demoUrl} />;
}
