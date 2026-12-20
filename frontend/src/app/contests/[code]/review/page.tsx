import { Metadata } from "next";
import { redirect, notFound } from "next/navigation";
import { getServerContest, getServerMe, getServerContestArticles } from "@/lib/server-api";
import ReviewQueueClient from "./ReviewQueueClient";

export const dynamic = "force-dynamic";
export const revalidate = 0;

interface PageProps {
  params: Promise<{ code: string }>;
  searchParams: Promise<{ article?: string }>;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { code } = await params;
  const contest = await getServerContest(code);

  if (!contest) {
    return {
      title: "Review Queue",
      description: "Evaluate article contest submissions.",
    };
  }

  return {
    title: `${contest.name} — Review Queue`,
    description: `Evaluate submissions and review entries for ${contest.name}.`,
    robots: { index: false, follow: false },
    openGraph: {
      title: `${contest.name} — Review Queue`,
      description: `Live review console for ${contest.name}.`,
    },
  };
}

export default async function ReviewPage({ params, searchParams }: PageProps) {
  const { code } = await params;
  const articleId = Number((await searchParams).article) || null;

  const [contest, user, articles] = await Promise.all([
    getServerContest(code),
    getServerMe(),
    getServerContestArticles(code, 200, undefined, "pending"),
  ]);

  if (!contest) {
    notFound();
  }

  // Multi-communal umbrella campaigns do not have a centralized review queue.
  if (contest.is_umbrella) {
    redirect(`/contests/${code}`);
  }

  return (
    <ReviewQueueClient
      code={code}
      initialContest={contest}
      initialUser={user}
      initialArticles={articles}
      initialArticleId={articleId}
    />
  );
}
