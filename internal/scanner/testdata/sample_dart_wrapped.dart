// Fixture for whole-file (multi-line) scanning + the universal detectors.
// Strings prefixed with "FOUND_" must be flagged even when the formatter wraps
// the literal onto its own line; "OK_" strings must never be flagged.

import 'package:flutter/material.dart';

class QrView extends StatelessWidget {
  const QrView({super.key, required this.trackingCode});

  final String trackingCode;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        // Formatter-wrapped custom widget — callee and literal on separate
        // lines. Line-by-line scanning missed this; whole-file catches it.
        AppText.body(
          'FOUND_Scan to track service progress',
          textAlign: TextAlign.center,
        ),
        // Wrapped standard widget.
        Text(
          'FOUND_Share with Customer',
        ),
        // Single-line custom widget — must still match.
        AppText.h1('FOUND_Welcome back'),
        // Already translated via .tr() (dotted key) — must NOT be flagged.
        AppText.caption(
          'OK_qr.trackingHint'.tr(),
        ),
        // Interpolated value — must NOT be flagged.
        AppText.label(
          'OK_code $trackingCode',
        ),
      ],
    );
  }
}
