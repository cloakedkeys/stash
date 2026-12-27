import React from "react";
import { FormattedMessage } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import TextUtils from "src/utils/text";

interface IProps {
  fileID: string;
  /** the file that becomes the primary one, if there is another */
  nextFile?: { path: string };
}

/** Says what happens to the scenes if their primary file is deleted. */
export const DeletePrimaryFileNote: React.FC<IProps> = ({
  fileID,
  nextFile,
}) => {
  // other scenes can be parts of the same file
  const { data } = GQL.useFindFileScenesQuery({
    variables: { id: fileID },
    fetchPolicy: "network-only",
  });
  const file = data?.findFile;
  const others = file?.__typename === "VideoFile" ? file.scenes.length - 1 : 0;

  return (
    <>
      <p>
        {nextFile ? (
          <FormattedMessage
            id="dialogs.delete_primary_file.next"
            values={{ file: TextUtils.fileNameFromPath(nextFile.path) }}
          />
        ) : (
          <FormattedMessage id="dialogs.delete_primary_file.last" />
        )}
      </p>
      {others > 0 && (
        <p className="font-weight-bold">
          <FormattedMessage
            id="dialogs.delete_primary_file.shared"
            values={{ count: others }}
          />
        </p>
      )}
    </>
  );
};
