import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Privacy notice · Syntropy",
  description: "How Syntropy uses the details you give when you register your company.",
};

// Read at request time so one image serves every deployment.
export const dynamic = "force-dynamic";

function privacyContact(): string | undefined {
  const v = process.env.SYNTROPY_PRIVACY_EMAIL?.trim();
  return v && /^[^\s@<>"]+@[^\s@<>"]+\.[^\s@<>"]+$/.test(v) ? v : undefined;
}

/**
 * Privacy notice for company registration (NDPA 2023 / GAID 2025: tell people
 * what is collected, why, for how long, and how to withdraw before collecting).
 * Bump registration.ConsentVersion in the API when this text changes.
 */
export default function PrivacyPage() {
  const contact = privacyContact();
  return (
    <main className="mx-auto max-w-2xl space-y-6 px-4 py-10 text-sm leading-relaxed">
      <p>
        <Link href="/register" className="text-primary underline underline-offset-4">
          Back to registration
        </Link>
      </p>
      <h1 className="text-2xl font-semibold">Privacy notice: registering your company</h1>
      <p className="text-muted-foreground">Version registration-privacy-2026-11-17</p>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold">What we collect</h2>
        <p>
          When you apply to register a company on Syntropy we collect your company name, type of business, state
          and city, how many locations and routers you expect, your name, work email, mobile number, and, if you
          choose to give them, how you heard about us and any notes. We also keep a one-way fingerprint of your
          network address (not the address itself) to stop abuse of the form.
        </p>
      </section>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold">Why we use it</h2>
        <p>
          We use these details only to confirm your email, review your application, contact you about it, and,
          if it&apos;s approved, set up your company&apos;s account with you as the owner. We rely on your consent
          and on taking steps you asked for before entering a contract with you. We only send product news if you
          tick the separate box for it.
        </p>
      </section>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold">How long we keep it</h2>
        <ul className="list-disc space-y-1 pl-5">
          <li>Applications whose email is never confirmed are deleted after 30 days.</li>
          <li>Applications we decline are deleted 90 days after the decision.</li>
          <li>
            For approved applications, your phone number, notes and how you heard about us are removed from the
            application 180 days after approval. Your account details then follow the terms of your account.
          </li>
        </ul>
      </section>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold">Who else sees it</h2>
        <p>
          Syntropy staff who review applications. Emails are sent through our email provider, Resend, which may
          process your email address outside Nigeria to deliver the message. We don&apos;t sell your details.
        </p>
      </section>

      <section className="space-y-2">
        <h2 className="text-lg font-semibold">Your rights</h2>
        <p>
          Under the Nigeria Data Protection Act 2023 you can ask to see, correct or delete your details, and you
          can withdraw your consent at any time. Withdrawing doesn&apos;t affect anything we did before.{" "}
          {contact ? (
            <>
              Email <a className="text-primary underline underline-offset-4" href={`mailto:${contact}`}>{contact}</a>{" "}
              to make a request.
            </>
          ) : (
            <>Reply to any email we sent you about your application to make a request.</>
          )}{" "}
          You can also complain to the Nigeria Data Protection Commission.
        </p>
      </section>
    </main>
  );
}
