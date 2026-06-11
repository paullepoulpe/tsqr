declare const trustedTypes: TrustedTypePolicyFactory;
trustedTypes.createPolicy("default", { createHTML: (s) => s });
