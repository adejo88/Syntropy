-- Portal branding default follows the Syntropy logo brand blue (#0069A8)
-- instead of the legacy electric-cyan placeholder.

ALTER TABLE sites
    ALTER COLUMN branding SET DEFAULT '{
        "logo_url": null,
        "primary_color": "#0069A8",
        "welcome_message": "Welcome",
        "support_phone": null,
        "support_whatsapp": null,
        "terms_url": null,
        "background_url": null
    }'::jsonb;
