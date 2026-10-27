import { CustomerAccount } from "@/components/portal/customer-account";

export default async function AccountPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = await params;
  return <CustomerAccount slug={slug} />;
}
