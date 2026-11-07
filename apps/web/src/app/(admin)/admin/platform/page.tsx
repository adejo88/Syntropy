import { redirect } from "next/navigation";

export default function PlatformRootPage() {
  redirect("/admin/platform/organizations");
}
