import 'package:flutter/material.dart';
import 'package:syntropy_pulse/app/theme.dart';

Future<bool> showConfirmSheet(
  BuildContext context, {
  required String title,
  required String body,
  required String action,
  required String semanticsLabel,
  required bool destructive,
}) async {
  final result = await showModalBottomSheet<bool>(
    context: context,
    useRootNavigator: true,
    showDragHandle: false,
    backgroundColor: pulseColorsOf(context).deepSpace,
    builder: (context) {
      return SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(24, 12, 24, 24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Center(
                child: Container(
                  width: 36,
                  height: 4,
                  decoration: BoxDecoration(color: Theme.of(context).dividerColor, borderRadius: BorderRadius.circular(99)),
                ),
              ),
              const SizedBox(height: 16),
              Text(title, style: Theme.of(context).textTheme.titleLarge),
              const SizedBox(height: 8),
              Text(body, style: Theme.of(context).textTheme.bodyLarge),
              const SizedBox(height: 24),
              Semantics(
                button: true,
                label: semanticsLabel,
                child: SizedBox(
                  height: 48,
                  child: FilledButton(
                    onPressed: () => Navigator.pop(context, true),
                    style: destructive
                        ? FilledButton.styleFrom(backgroundColor: Theme.of(context).colorScheme.error)
                        : null,
                    child: Text(action),
                  ),
                ),
              ),
            ],
          ),
        ),
      );
    },
  );
  return result ?? false;
}
