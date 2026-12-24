import 'package:flutter_test/flutter_test.dart';
import 'package:im_flutter_example/main.dart';

void main() {
  testWidgets('login page renders core inputs', (tester) async {
    await tester.pumpWidget(const ImExampleApp());
    expect(find.text('IM Flutter 登录'), findsOneWidget);
    expect(find.text('登录'), findsOneWidget);
  });
}
