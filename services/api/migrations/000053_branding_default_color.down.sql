ALTER TABLE sites
    ALTER COLUMN branding SET DEFAULT '{
        "logo_url": null,
        "primary_color": "#22D3EE",
        "welcome_message": "Welcome",
        "support_phone": null,
        "support_whatsapp": null,
        "terms_url": null,
        "background_url": null
    }'::jsonb;
